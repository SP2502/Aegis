#!/usr/bin/env python3
"""Linux/Unix smoke: compiled CLI/daemon, local fake upstream, UDP/TCP, reload, idle metrics.
No public DNS traffic and no system DNS changes. Requires Python 3 and Go on PATH.
"""
import json, os, pathlib, selectors, signal, socket, struct, subprocess, tempfile, threading, time
ROOT=pathlib.Path(__file__).resolve().parents[1]

def request(host,kind=1):
    name=b''.join(bytes([len(v)])+v.encode('ascii') for v in host.split('.'))+b'\0'
    return struct.pack('!6H',1234,0x100,1,0,0,0)+name+struct.pack('!HH',kind,1)
def recv_exact(sock,n):
    b=b''
    while len(b)<n:
        p=sock.recv(n-len(b))
        if not p: raise RuntimeError('short frame')
        b+=p
    return b

def main():
    subprocess.run(['go','build','-o','bin/aegisd','./cmd/aegisd'],cwd=ROOT,check=True)
    subprocess.run(['go','build','-o','bin/aegisctl','./cmd/aegisctl'],cwd=ROOT,check=True)
    quit_event=threading.Event()
    udp=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);udp.bind(('127.0.0.1',0));udp.settimeout(.1)
    upstream_port=udp.getsockname()[1]
    tcp=socket.socket();tcp.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1);tcp.bind(('127.0.0.1',upstream_port));tcp.listen(4);tcp.settimeout(.1)
    def answer(q):
        kind=struct.unpack('!H',q[-4:-2])[0]
        data=socket.inet_pton(socket.AF_INET,'192.0.2.44') if kind==1 else socket.inet_pton(socket.AF_INET6,'2001:db8::44')
        return q[:2]+struct.pack('!5H',0x8180,1,1,0,0)+q[12:]+b'\xc0\x0c'+struct.pack('!HHIH',kind,1,60,len(data))+data
    def serve_udp():
        while not quit_event.is_set():
            try:q,peer=udp.recvfrom(4096);udp.sendto(answer(q),peer)
            except socket.timeout:pass
    def serve_tcp():
        while not quit_event.is_set():
            try:c,_=tcp.accept()
            except socket.timeout:continue
            with c:
                c.settimeout(1);n=struct.unpack('!H',recv_exact(c,2))[0];r=answer(recv_exact(c,n));c.sendall(struct.pack('!H',len(r))+r)
    threads=[threading.Thread(target=serve_udp),threading.Thread(target=serve_tcp)]
    for th in threads:th.start()
    daemon=None
    try:
        with tempfile.TemporaryDirectory(prefix='aegis-smoke-') as td:
            path=str(pathlib.Path(td)/'config.json');d=str(ROOT/'bin/aegisd');ctl=str(ROOT/'bin/aegisctl')
            subprocess.run([d,'config','init','--config',path],check=True)
            subprocess.run([ctl,'--config',path,'rules','add','blocked.example'],check=True)
            # Configure while stopped; live managed mutations remain IPC-only.
            cfg=json.loads(pathlib.Path(path).read_text());cfg['safesearch']={'enabled':True,'providers':['google','bing']};pathlib.Path(path).write_text(json.dumps(cfg))
            listen=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);listen.bind(('127.0.0.1',0));port=listen.getsockname()[1];listen.close()
            started_at=time.monotonic()
            daemon=subprocess.Popen([d,'run','--dev','--config',path,'--listen',f'127.0.0.1:{port}','--upstream',f'127.0.0.1:{upstream_port}'],stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
            sel=selectors.DefaultSelector();sel.register(daemon.stdout,selectors.EVENT_READ)
            if not sel.select(5):raise RuntimeError('daemon startup timed out')
            startup=json.loads(daemon.stdout.readline());sel.close();startup_ms=(time.monotonic()-started_at)*1000
            if startup['health']['system_attached']:raise RuntimeError('false system attachment')
            def query(host,transport='udp',kind=1):
                packet=request(host,kind)
                with socket.socket(socket.AF_INET,socket.SOCK_DGRAM if transport=='udp' else socket.SOCK_STREAM) as c:
                    c.settimeout(2);c.connect(('127.0.0.1',port))
                    if transport=='udp':c.send(packet);r=c.recv(65535)
                    else:c.sendall(struct.pack('!H',len(packet))+packet);n=struct.unpack('!H',recv_exact(c,2))[0];r=recv_exact(c,n)
                code=struct.unpack('!H',r[2:4])[0]&15;count=struct.unpack('!H',r[6:8])[0]
                return code,count,r
            checks=[]
            for transport in ['udp','tcp']:
                for kind in [1,28]:
                    code,count,_=query('sub.blocked.example',transport,kind);assert code==3 and count==0
                    code,count,r= query('allowed.example',transport,kind);assert code==0 and count==1
                    expected=socket.inet_pton(socket.AF_INET,'192.0.2.44') if kind==1 else socket.inet_pton(socket.AF_INET6,'2001:db8::44');assert r.endswith(expected)
                    checks.append(f'{transport} type{kind}: block and forward passed')
            for transport in ['udp','tcp']:
                for kind in [1,28]:
                    for host,target in [('www.google.com','forcesafesearch.google.com'),('www.bing.com','strict.bing.com'),('edgeservices.bing.com','strict.bing.com')]:
                        code,count,r=query(host,transport,kind);assert code==0 and count==2
                        labels=b''.join(bytes([len(v)])+v.encode('ascii') for v in target.split('.'))+b'\0'
                        assert labels in r
            verdict=subprocess.check_output([ctl,'--config',path,'rules','test','www.google.com'],text=True)
            assert json.loads(verdict)['decision']['action']=='REDIRECT'
            checks.append('compiled daemon Google/Bing CNAME mappings: UDP/TCP A/AAAA; offline CLI uses same Core')
            # Offline update is deliberately not advertised as live IPC. Unix SIGHUP requests reload.
            subprocess.run([ctl,'--config',path,'rules','add','reload.example'],check=True)
            daemon.send_signal(signal.SIGHUP)
            deadline=time.monotonic()+2
            while query('reload.example')[0]!=3:
                if time.monotonic()>deadline:raise RuntimeError('reload not applied')
                time.sleep(.01)
            checks.append('SIGHUP reload changed live policy')
            # Corrupt reload must preserve the running valid snapshot and connectivity.
            original=pathlib.Path(path).read_bytes();pathlib.Path(path).write_text('{corrupt');daemon.send_signal(signal.SIGHUP);time.sleep(.1)
            assert query('reload.example')[0]==3 and query('allowed.example')[0]==0
            pathlib.Path(path).write_bytes(original);checks.append('corrupt reload retained previous policy')
            metrics={'measurement_status':'UNAVAILABLE: process smaps_rollup not accessible in this environment'}
            proc=pathlib.Path('/proc')/str(startup['process_id'])
            if (proc/'smaps_rollup').exists():
                def cpu():
                    fields=(proc/'stat').read_text().rsplit(')',1)[1].split();return (int(fields[11])+int(fields[12]))/os.sysconf('SC_CLK_TCK')
                def mem():
                    vals={line.split(':')[0]:int(line.split()[1]) for line in (proc/'smaps_rollup').read_text().splitlines() if ':' in line and len(line.split())>=2 and line.split()[1].isdigit()}
                    return vals.get('Private_Clean',0)+vals.get('Private_Dirty',0), vals['Rss']
                time.sleep(2);c0=cpu();t0=time.monotonic();samples=[]
                for _ in range(10):time.sleep(1);samples.append(mem())
                elapsed=time.monotonic()-t0
                metrics={'idle_observation_seconds':round(elapsed,2),'idle_one_logical_cpu_percent':round((cpu()-c0)/elapsed*100,3),'max_linux_private_mib':round(max(x[0] for x in samples)/1024,2),'max_linux_rss_mib':round(max(x[1] for x in samples)/1024,2),'workload':'two sample rules plus eight UDP/TCP A/AAAA queries and reloads; 2s warmup then 10s idle; Linux /proc; not Windows validation'}
            stop_at=time.monotonic();daemon.send_signal(signal.SIGTERM);daemon.communicate(timeout=3);shutdown_ms=(time.monotonic()-stop_at)*1000;assert daemon.returncode==0;daemon=None;checks.append('SIGTERM graceful shutdown')
            metrics.update({'linux_compiled_daemon_startup_ms':round(startup_ms,3),'linux_graceful_shutdown_ms':round(shutdown_ms,3),'dataset_loaded':False})
            print(json.dumps({'checks':checks,'metrics':metrics},indent=2))
    finally:
        if daemon is not None:daemon.kill();daemon.communicate()
        quit_event.set()
        for th in threads:th.join(2)
        udp.close();tcp.close()
if __name__=='__main__':main()
