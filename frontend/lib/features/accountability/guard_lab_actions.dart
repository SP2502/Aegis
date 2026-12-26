import 'package:flutter/material.dart';

import '../../core/backend/client.dart';
import '../../core/backend/models.dart';
import '../../core/protocol/protocol.dart';

Future<void> runGuardLabAction(
  BuildContext context,
  BackendClient client,
  List<String> args,
) async {
  if (args.first == 'lab') {
    await client.call('lab.advanceCooldown');
    return;
  }
  final command = args[1];
  final config = objectOf(await client.call('config.get'));
  final version = config['policy_version'];
  if (version is! int) {
    throw const BackendException(
      'INVALID_RESPONSE',
      'Missing test policy version.',
    );
  }
  final payload = <String, dynamic>{'expected_version': version};
  switch (args.first) {
    case 'protection':
      await client.call('protection.setCategoryEnabled', {
        ...payload,
        'category': 'adult',
        'enabled': command == 'enable',
        if (command == 'disable') 'confirm_cooldown': true,
      });
      return;
    case 'safesearch':
      final saved = objectOf(config['safesearch'])['providers'];
      await client.call('safesearch.configure', {
        ...payload,
        'enabled': command == 'restore',
        'providers': command == 'disable'
            ? <String>[]
            : saved is List && saved.isNotEmpty
            ? saved
            : ['google', 'bing'],
        if (command == 'disable') 'confirm_approval': true,
      });
      return;
  }
  payload['command'] = switch (command) {
    'approve' => 'approve_partner',
    'recover' => 'partner_recovery',
    _ => command.replaceAll('-', '_'),
  };
  if (command.endsWith('cooldown')) {
    payload['hours'] = int.parse(args[2]);
  }
  if (command == 'request' || command == 'approve') {
    payload['action'] = switch (args[2]) {
      'disable-adult' => 'DISABLE_ADULT_FILTER',
      'disable-safesearch' => 'DISABLE_SAFESEARCH',
      'switch-to-cooldown' => 'SWITCH_TO_COOLDOWN',
      'switch-to-partner' => 'SWITCH_TO_PARTNER',
      'turn-off-guard' => 'TURN_OFF_GUARD',
      'uninstall' => 'UNINSTALL',
      _ => null,
    };
  }
  final enrolling = command == 'arm-partner' || command == 'switch-partner';
  if (enrolling || command == 'approve') {
    if (!context.mounted) return;
    final secret = await showDialog<String>(
      context: context,
      builder: (_) => _LabPassphraseDialog(confirm: enrolling),
    );
    if (secret == null) {
      throw const BackendException('CANCELLED', 'Test authorization canceled.');
    }
    payload['secret'] = secret;
  }
  await client.call('commitment.requestChange', payload);
}

class _LabPassphraseDialog extends StatefulWidget {
  const _LabPassphraseDialog({required this.confirm});

  final bool confirm;

  @override
  State<_LabPassphraseDialog> createState() => _LabPassphraseDialogState();
}

class _LabPassphraseDialogState extends State<_LabPassphraseDialog> {
  String _secret = '', _repeat = '';
  String? _error;

  void _submit() {
    if (_secret.isEmpty || (widget.confirm && _secret != _repeat)) {
      setState(
        () => _error = widget.confirm
            ? 'Enter the same test passphrase twice.'
            : 'Enter your test partner passphrase.',
      );
      return;
    }
    Navigator.pop(context, _secret);
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(
      widget.confirm ? 'Set test partner passphrase' : 'Test partner approval',
    ),
    content: SizedBox(
      width: 360,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          TextField(
            autofocus: true,
            obscureText: true,
            autocorrect: false,
            enableSuggestions: false,
            decoration: InputDecoration(
              labelText: 'Test passphrase',
              helperText: widget.confirm ? 'Use at least 12 characters.' : null,
              errorText: _error,
            ),
            onChanged: (value) => _secret = value,
            onSubmitted: widget.confirm ? null : (_) => _submit(),
          ),
          if (widget.confirm)
            TextField(
              obscureText: true,
              autocorrect: false,
              enableSuggestions: false,
              decoration: const InputDecoration(
                labelText: 'Confirm test passphrase',
              ),
              onChanged: (value) => _repeat = value,
              onSubmitted: (_) => _submit(),
            ),
        ],
      ),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.pop(context),
        child: const Text('Cancel'),
      ),
      FilledButton(onPressed: _submit, child: const Text('Continue')),
    ],
  );
}
