const $ = (id) => document.getElementById(id);

const top_ = document.querySelector('.top');
const onScroll = () => top_.classList.toggle('solid', scrollY > 24);
addEventListener('scroll', onScroll, { passive: true });
onScroll();

// The lock: each button carries the shortened reply from the real test log.
const attempts = [...document.querySelectorAll('#tries button')];
const show = (button) => {
  for (const b of attempts) b.setAttribute('aria-pressed', b === button);
  button.classList.add('done');
  $('tried').textContent = button.textContent;
  $('said').textContent = button.dataset.r;
  const s = Number(button.dataset.t);
  $('back').textContent = s ? `Confirmed ${s} second${s > 1 ? 's' : ''} later.` : 'It never stopped.';
  const n = attempts.filter((b) => b.classList.contains('done')).length;
  $('count').textContent = n === attempts.length ? 'You tried all 24. All 24 held.' : `You’ve tried ${n} of ${attempts.length}. All ${attempts.length} held.`;
};
for (const b of attempts) b.addEventListener('click', () => show(b));
show(attempts[2]);

// The wait
const when = () => {
  const h = Number(document.querySelector('#hours input:checked').value);
  const at = new Date(Date.now() + h * 36e5);
  $('when').textContent = at.toLocaleString('en-GB', { weekday: 'long', hour: '2-digit', minute: '2-digit' }).replace(/,? at |, /, ' at ');
};
$('hours').addEventListener('change', when);
when();
setInterval(when, 30000);
