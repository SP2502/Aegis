import 'models.dart';

enum ProtectionLevel { on, attention, off, unavailable }

enum ProtectionAction { none, turnOn, openHealth, retry }

/// The one plain answer to "am I protected?", derived only from what the
/// service reports. Every screen uses this, so they can never disagree.
class ProtectionView {
  const ProtectionView(
    this.level,
    this.title,
    this.detail, [
    this.action = ProtectionAction.none,
  ]);

  final ProtectionLevel level;
  final String title, detail;
  final ProtectionAction action;

  bool get isOn => level == ProtectionLevel.on;

  factory ProtectionView.of(BackendSnapshot s, {bool connecting = false}) {
    if (!s.connected) {
      return connecting
          ? const ProtectionView(
              ProtectionLevel.unavailable,
              'Checking protection…',
              'Asking the background service for its current state.',
            )
          : const ProtectionView(
              ProtectionLevel.unavailable,
              'Aegis isn’t responding',
              'The background service must be running for filtering to work. Opening this window does not start or activate protection.',
              ProtectionAction.retry,
            );
    }
    final network = s.network;
    if (network['state'] == 'ISOLATED') {
      return const ProtectionView(
        ProtectionLevel.off,
        'Test mode',
        'This window uses a private test service. Windows settings are not involved.',
      );
    }
    if (network['recovery_required'] == true) {
      return const ProtectionView(
        ProtectionLevel.attention,
        'Your DNS settings need repair',
        'Aegis could not put the original Windows DNS settings back. Open Fix a problem for the next step.',
        ProtectionAction.openHealth,
      );
    }
    if (network['verified'] == true) {
      if (s.categories.enabled['adult'] != true || !s.dataset.verified) {
        return const ProtectionView(
          ProtectionLevel.attention,
          'Adult sites are not blocked',
          'Aegis is running, but blocking adult sites is off or its list is missing.',
        );
      }
      final pictures = s.safeSearch.enabled
          ? 'Porn sites don’t open, and explicit pictures are kept out of search.'
          : 'Porn sites don’t open. Search can still show explicit pictures.';
      final vpn = network['reason_code'] == 'VPN_DNS_FILTERED_BYPASS_POSSIBLE';
      return ProtectionView(
        ProtectionLevel.on,
        'Adult content is blocked',
        vpn
            ? '$pictures This works together with your VPN.'
            : '$pictures It keeps working when this window is closed.',
      );
    }
    if (network['system_dns_configured'] == true) {
      return const ProtectionView(
        ProtectionLevel.attention,
        'Filtering isn’t confirmed',
        'Windows is set to use Aegis, but the last check did not pass. Check your internet connection first.',
        ProtectionAction.openHealth,
      );
    }
    return switch (network['reason_code']) {
      'DNS_RESUME_PENDING' => const ProtectionView(
        ProtectionLevel.attention,
        'Filtering is coming back on',
        'Aegis is reconnecting to your network.',
      ),
      'DNS_RESUME_WAITING_FOR_NETWORK' => const ProtectionView(
        ProtectionLevel.attention,
        'Waiting for a network',
        'This PC is offline. Filtering comes back on by itself when your usual network returns.',
      ),
      'DNS_RESUME_NETWORK_CONFLICT' => const ProtectionView(
        ProtectionLevel.attention,
        'Filtering is paused',
        'Another network is in use. Aegis comes back on by itself when your usual network returns.',
      ),
      'DNS_RESUME_VPN_FAILED' => const ProtectionView(
        ProtectionLevel.attention,
        'Not filtering through your VPN',
        'This VPN is not letting Aegis in. Aegis keeps trying. Disconnect the VPN to be filtered now.',
      ),
      'DNS_RESUME_VPN_DISCONNECTED' => const ProtectionView(
        ProtectionLevel.attention,
        'Waiting for your VPN',
        'Your VPN is not connected and is holding this PC’s internet, as a kill switch does. Aegis comes back when the VPN connects or is turned off.',
      ),
      'DNS_RESUME_NETWORK_CHANGED' => const ProtectionView(
        ProtectionLevel.off,
        'This network isn’t set up yet',
        'You are on a different network from the one you approved. Turn filtering on to use it here.',
        ProtectionAction.turnOn,
      ),
      'DNS_RESUME_UPSTREAM_UNREACHABLE' => const ProtectionView(
        ProtectionLevel.attention,
        'Filtering is paused',
        'Your network is not answering website lookups reliably. Aegis keeps trying and comes back on by itself.',
      ),
      'DNS_RESUME_BIND_FAILED' => const ProtectionView(
        ProtectionLevel.attention,
        'Another program is in the way',
        'Something else on this PC is using the DNS port Aegis needs. Aegis keeps trying.',
        ProtectionAction.openHealth,
      ),
      'DNS_RESUME_FAILED' => const ProtectionView(
        ProtectionLevel.off,
        'Filtering didn’t come back on',
        'Aegis could not reconnect to Windows DNS after a restart or network change.',
        ProtectionAction.turnOn,
      ),
      _ => const ProtectionView(
        ProtectionLevel.off,
        'Adult content is not blocked',
        'Nothing on this PC is being filtered right now.',
        ProtectionAction.turnOn,
      ),
    };
  }
}

/// Search engines that share one switch. YouTube is a separate choice, because
/// Restricted Mode also hides comments and many ordinary videos.
const searchEngines = ['google', 'bing', 'duckduckgo', 'brave', 'ecosia'];

enum SuggestionTarget { protection, safeSearch, accountability, health }

class Suggestion {
  const Suggestion(this.title, this.detail, this.button, this.target);
  final String title, detail, button;
  final SuggestionTarget target;

  /// The single most useful next step, or null when nothing needs doing.
  /// It stays quiet until filtering itself is on.
  static Suggestion? next(BackendSnapshot s) {
    if (s.network['verified'] != true ||
        s.network['recovery_required'] == true) {
      return null;
    }
    if (!s.dataset.verified) {
      return const Suggestion(
        'The list of adult sites isn’t loaded',
        'Aegis has nothing to block from until it is.',
        'Check it',
        SuggestionTarget.health,
      );
    }
    if (s.categories.enabled['adult'] == false) {
      return const Suggestion(
        'Turn adult blocking back on',
        'It is switched off, so porn sites open normally.',
        'Block adult sites',
        SuggestionTarget.protection,
      );
    }
    if (!s.safeSearch.enabled) {
      return const Suggestion(
        'Search still shows explicit pictures',
        'Safe search removes them from Google, Bing and others.',
        'Turn on safe search',
        SuggestionTarget.safeSearch,
      );
    }
    final missing = searchEngines
        .where((id) => s.safeSearch.offers(id))
        .where((id) => !s.safeSearch.selected.contains(id))
        .length;
    if (missing > 0) {
      return Suggestion(
        missing == 1
            ? 'One search engine still shows explicit pictures'
            : '$missing search engines still show explicit pictures',
        'Turn on safe search for all of them with one approval.',
        'Cover them all',
        SuggestionTarget.safeSearch,
      );
    }
    if (objectOf(s.coverage['guard'])['locked'] == false) {
      return const Suggestion(
        'Lock it while you’re strong',
        'Right now you could switch all of this off in a moment of weakness. A lock makes you wait, or ask someone you trust.',
        'Set my lock',
        SuggestionTarget.accountability,
      );
    }
    return null;
  }
}
