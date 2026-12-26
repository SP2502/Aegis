import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';

import '../../design/components.dart';
import '../../design/icons.dart';

typedef SiteLookup = Future<List<InternetAddress>> Function(String host);

Future<List<InternetAddress>> _systemLookup(String host) =>
    InternetAddress.lookup(host).timeout(const Duration(seconds: 6));

/// Accepts what people paste: a full address, or just the name.
String? siteHost(String input) {
  var value = input.trim().toLowerCase();
  if (value.isEmpty || value.contains(RegExp(r'\s'))) return null;
  if (!value.contains('://')) value = 'https://$value';
  final host = Uri.tryParse(value)?.host ?? '';
  return RegExp(r'^[^.]+(\.[^.]+)+$').hasMatch(host) && host.length <= 253
      ? host
      : null;
}

/// Looks a website up through Windows, exactly as an ordinary app would.
class SiteCheck extends StatefulWidget {
  const SiteCheck({
    super.key,
    required this.filteringOn,
    this.enabled = true,
    this.initialHost,
    this.lookup = _systemLookup,
  });

  final bool filteringOn, enabled;

  /// Checked straight away when given.
  final String? initialHost;
  final SiteLookup lookup;

  @override
  State<SiteCheck> createState() => _SiteCheckState();
}

class _SiteCheckState extends State<SiteCheck> {
  final _input = TextEditingController();
  bool _checking = false;
  (Tone, IconData, String)? _result;

  @override
  void initState() {
    super.initState();
    if (widget.initialHost != null) {
      _input.text = widget.initialHost!;
      if (widget.enabled) _check();
    }
  }

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  Future<void> _check() async {
    if (_checking) return;
    final host = siteHost(_input.text);
    if (host == null) {
      setState(
        () => _result = (
          Tone.warn,
          AegisIcons.edit,
          'Enter a website such as example.com.',
        ),
      );
      return;
    }
    setState(() {
      _checking = true;
      _result = null;
    });
    late final (Tone, IconData, String) result;
    try {
      final found = await widget.lookup(host);
      final reachable = found.any(
        (a) => a.address != '0.0.0.0' && a.address != '::',
      );
      result = reachable
          ? (Tone.neutral, AegisIcons.website, '$host is not blocked.')
          : (Tone.good, AegisIcons.block, '$host is blocked.');
    } on TimeoutException {
      result = (
        Tone.warn,
        AegisIcons.waiting,
        'No answer. Check your internet connection and try again.',
      );
    } on SocketException catch (error) {
      // 11001: Windows was told that the name does not exist. A blocked site
      // and a mistyped one look the same from here.
      result = error.osError?.errorCode == 11001
          ? (
              widget.filteringOn ? Tone.good : Tone.neutral,
              AegisIcons.block,
              widget.filteringOn
                  ? '$host doesn’t open here. It is blocked, or it doesn’t exist.'
                  : '$host doesn’t exist, or can’t be reached.',
            )
          : (
              Tone.warn,
              AegisIcons.offline,
              'The lookup failed. Check your internet connection.',
            );
    }
    if (!mounted) return;
    setState(() {
      _checking = false;
      _result = result;
    });
  }

  @override
  Widget build(BuildContext context) {
    final result = _result;
    return SectionCard(
      title: 'Check a website',
      subtitle: 'See whether it opens on this PC right now.',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _input,
                  enabled: widget.enabled,
                  decoration: const InputDecoration(hintText: 'example.com'),
                  onSubmitted: (_) => _check(),
                ),
              ),
              const SizedBox(width: 8),
              OutlinedButton(
                onPressed: widget.enabled && !_checking ? _check : null,
                child: Text(_checking ? 'Checking…' : 'Check'),
              ),
            ],
          ),
          if (result != null) ...[
            const SizedBox(height: 12),
            NoteBar(result.$3, icon: result.$2, tone: result.$1),
          ],
        ],
      ),
    );
  }
}
