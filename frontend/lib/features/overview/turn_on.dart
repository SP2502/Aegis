import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/platform/elevation.dart';
import '../../core/protocol/protocol.dart';
import '../../design/components.dart';

/// Changing Windows DNS needs the user's confirmation here and then
/// administrator approval; this window itself is never elevated.
Future<void> turnOnFiltering(
  BuildContext context,
  BackendController controller,
) async {
  final consent = await confirmAction(
    context,
    'Turn on filtering?',
    'Aegis will send this PC’s website lookups through its own filter, and do so again after restarts. Disconnect any VPN first; after that, Aegis also filters through your VPN by setting a DNS rule while it is connected.\n\nTo turn it off later, run "aegisctl --yes network deactivate" as administrator.',
    action: 'Turn on',
  );
  if (!consent || !context.mounted) return;
  if (controller.fixtureMode || controller.guardLab) {
    notice(context, 'Preview only. No Windows settings were changed.');
    return;
  }
  try {
    await controller.runElevatedAction(
      () => Elevation.run(const [
        '--yes',
        'network',
        'activate',
        '--resume-on-restart',
      ]),
    );
  } on BackendException catch (e) {
    if (!context.mounted) return;
    notice(
      context,
      e.code == 'ADMIN_COMMAND_FAILED'
          ? 'Filtering was not turned on. A VPN or an unsupported network adapter is the usual cause.'
          : e.message,
    );
    return;
  }
  if (!context.mounted) return;
  notice(
    context,
    controller.snapshot.network['verified'] == true
        ? 'Filtering is on.'
        : 'Filtering is not confirmed yet. Open Fix a problem to check.',
  );
}
