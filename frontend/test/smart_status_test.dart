import 'dart:io';

import 'package:aegis_desktop/app/command_bar.dart';
import 'package:aegis_desktop/core/backend/client.dart';
import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/backend/models.dart';
import 'package:aegis_desktop/core/backend/protection_state.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';
import 'package:aegis_desktop/features/overview/site_check.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

import 'widgets_test.dart' show launch;

class _LimitedClient implements BackendClient {
  final inner = FixtureClient();
  final calls = <String>[];

  @override
  Future<Object?> call(String operation, [Json payload = const {}]) {
    calls.add(operation);
    if (const {
      'config.get',
      'commitment.getStatus',
      'rules.list',
    }.contains(operation)) {
      throw const BackendException('PERMISSION_REQUIRED', 'Administrator only');
    }
    return inner.call(operation, payload);
  }

  @override
  Future<void> close() => inner.close();
}

BackendSnapshot _snapshot(Json network, {Json? coverage, bool adult = true}) =>
    BackendSnapshot(
      connected: true,
      network: network,
      coverage: coverage,
      dataset: {'available': true, 'signature_verified': true},
      safeSearch: {'policy_enabled': true},
      categories: {
        'settings': {
          'adult': adult,
          'gambling': true,
          'malware': true,
          'phishing': true,
        },
        'policy_version': 1,
      },
    );

void main() {
  test('only a verified Windows connection reads as on', () {
    ProtectionView of(Json network) => ProtectionView.of(_snapshot(network));
    expect(of({'verified': true}).isOn, isTrue);
    for (final network in <Json>[
      {},
      {'verified': false, 'system_dns_configured': true},
      {'verified': true, 'recovery_required': true},
      {'reason_code': 'DNS_RESUME_PENDING'},
      {'reason_code': 'SOMETHING_NEW'},
    ]) {
      expect(of(network).isOn, isFalse, reason: '$network');
    }
    expect(ProtectionView.of(BackendSnapshot()).isOn, isFalse);
  });

  test('each reason offers the step that can help', () {
    ProtectionAction action(String reason) =>
        ProtectionView.of(_snapshot({'reason_code': reason})).action;
    expect(action('NOT_ATTACHED'), ProtectionAction.turnOn);
    expect(action('DNS_RESUME_NETWORK_CHANGED'), ProtectionAction.turnOn);
    // Turning on would fail while a VPN is connected.
    expect(action('DNS_RESUME_NETWORK_CONFLICT'), ProtectionAction.none);
  });

  test('suggestions wait for filtering and then go one at a time', () {
    const unlocked = {
      'guard': {'locked': false},
    };
    expect(Suggestion.next(_snapshot({}, coverage: unlocked)), isNull);
    expect(
      Suggestion.next(
        _snapshot({'verified': true}, coverage: unlocked, adult: false),
      )?.target,
      SuggestionTarget.protection,
    );
    expect(
      Suggestion.next(
        _snapshot({'verified': true}, coverage: unlocked),
      )?.target,
      SuggestionTarget.accountability,
    );
    expect(
      Suggestion.next(
        _snapshot(
          {'verified': true},
          coverage: {
            'guard': {'locked': true},
          },
        ),
      ),
      isNull,
    );
  });

  test('administrator-only reads are asked for once', () async {
    final client = _LimitedClient();
    final controller = BackendController(client);
    addTearDown(controller.dispose);
    await controller.refresh();
    final first = client.calls.length;
    await controller.refresh();
    expect(client.calls.where((op) => op == 'rules.list'), hasLength(1));
    expect(client.calls.where((op) => op == 'config.get'), hasLength(1));
    expect(client.calls.length - first, first - 3);
    expect(controller.snapshot.rulesReadable, isFalse);
    expect(controller.snapshot.connected, isTrue);
  });

  test('returning to the window quickly reuses fresh status', () async {
    var now = DateTime.utc(2026);
    final client = _LimitedClient();
    final controller = BackendController(client, now: () => now);
    addTearDown(controller.dispose);
    await controller.refresh();
    final before = client.calls.length;
    controller.setObserving(true);
    await Future<void>.delayed(Duration.zero);
    expect(client.calls.length, before);
    now = now.add(const Duration(seconds: 6));
    controller.setObserving(true);
    await controller.refresh();
    expect(client.calls.length, greaterThan(before));
  });

  test('website input accepts pasted addresses', () {
    expect(siteHost(' https://WWW.Example.com/page?q=1 '), 'www.example.com');
    expect(siteHost('example.com'), 'example.com');
    for (final bad in ['', 'example', 'two words.com', 'https://']) {
      expect(siteHost(bad), isNull, reason: bad);
    }
  });

  testWidgets('website check never calls a missing name simply blocked', (
    tester,
  ) async {
    Future<void> check(SiteLookup lookup, String expected) async {
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: SiteCheck(
              key: UniqueKey(),
              filteringOn: true,
              lookup: lookup,
            ),
          ),
        ),
      );
      await tester.enterText(find.byType(TextField), 'example.com');
      await tester.tap(find.text('Check'));
      await tester.pumpAndSettle();
      expect(find.text(expected), findsOneWidget);
    }

    await check(
      (_) async => [InternetAddress('192.0.2.1')],
      'example.com is not blocked.',
    );
    await check(
      (_) async => [InternetAddress('0.0.0.0')],
      'example.com is blocked.',
    );
    await check(
      (_) async =>
          throw const SocketException('', osError: OSError('not found', 11001)),
      'example.com doesn’t open here. It is blocked, or it doesn’t exist.',
    );
    await check(
      (_) async => throw const SocketException('offline'),
      'The lookup failed. Check your internet connection.',
    );
  });

  test('command search needs every word to match', () {
    final commands = [
      Command('System Health', Icons.abc, () {}, words: 'problem repair'),
      Command('Settings', Icons.abc, () {}, words: 'theme'),
    ];
    List<String> find(String q) =>
        matchCommands(commands, q).map((c) => c.label).toList();
    expect(find(''), hasLength(2));
    expect(find('hea'), ['System Health']);
    expect(find('sys rep'), ['System Health']);
    expect(find('sys theme'), isEmpty);
  });

  testWidgets('Ctrl+K opens pages and offers website actions', (tester) async {
    await launch(tester);
    Future<void> open() async {
      await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
      await tester.sendKeyEvent(LogicalKeyboardKey.keyK);
      await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
      await tester.pumpAndSettle();
    }

    await open();
    await tester.enterText(find.byType(TextField).last, 'repair');
    await tester.pumpAndSettle();
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(find.text('Parts of Aegis'), findsOneWidget);

    await open();
    await tester.enterText(
      find.byType(TextField).last,
      'https://example.com/x',
    );
    await tester.pumpAndSettle();
    expect(find.text('Check example.com'), findsOneWidget);
    expect(find.text('Always block example.com'), findsOneWidget);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('Check example.com'), findsNothing);
  });

  test('uncovered search engines are suggested before a commitment', () {
    BackendSnapshot snap(List<String> on) => BackendSnapshot(
      connected: true,
      network: {'verified': true},
      coverage: {
        'guard': {'locked': false},
      },
      dataset: {'available': true, 'signature_verified': true},
      safeSearch: {
        'policy_enabled': true,
        'providers': [
          for (final id in [...searchEngines, 'youtube'])
            {'provider_id': id, 'configured_enabled': on.contains(id)},
        ],
      },
    );
    expect(
      Suggestion.next(snap(['google', 'bing']))?.title,
      '3 search engines still show explicit pictures',
    );
    // YouTube stays the user's own choice.
    expect(
      Suggestion.next(snap(searchEngines))?.target,
      SuggestionTarget.accountability,
    );
  });

  testWidgets('one button covers every search engine but not YouTube', (
    tester,
  ) async {
    final c = await launch(tester, safeEnabled: false);
    await tester.tap(find.text('Safe search').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Turn on all'));
    await tester.pumpAndSettle();
    expect(c.snapshot.safeSearch.selected, searchEngines.toSet());
    expect(find.text('Turn on all'), findsNothing);
  });

  test('filtering through the VPN reads as on, and a failure does not', () {
    final on = ProtectionView.of(
      _snapshot({
        'verified': true,
        'system_dns_configured': true,
        'reason_code': 'VPN_DNS_FILTERED_BYPASS_POSSIBLE',
      }),
    );
    expect(on.isOn, isTrue);
    expect(on.detail, contains('your VPN'));
    final failed = ProtectionView.of(
      _snapshot({'reason_code': 'DNS_RESUME_VPN_FAILED'}),
    );
    expect(failed.level, ProtectionLevel.attention);
    expect(
      ProtectionView.of(
        _snapshot({'reason_code': 'DNS_RESUME_VPN_DISCONNECTED'}),
      ).title,
      'Waiting for your VPN',
    );
    // The reason alone is never enough to claim protection.
    expect(
      ProtectionView.of(
        _snapshot({'reason_code': 'VPN_DNS_FILTERED_BYPASS_POSSIBLE'}),
      ).isOn,
      isFalse,
    );
  });
}
