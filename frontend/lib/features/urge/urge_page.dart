import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/protection_state.dart';
import '../../core/journey.dart';
import '../../design/icons.dart';
import '../../design/theme.dart';
import '../overview/horizon.dart';
import 'block_site.dart';

enum _Stage { ready, riding, passed, slipped }

/// Ten minutes with something to do in each of them. The light comes up as
/// they pass.
class UrgePage extends StatefulWidget {
  const UrgePage({
    super.key,
    required this.controller,
    required this.journey,
    this.startNow = false,
  });

  final BackendController controller;
  final Journey journey;
  final bool startNow;

  @override
  State<UrgePage> createState() => _UrgePageState();
}

class _UrgePageState extends State<UrgePage>
    with SingleTickerProviderStateMixin {
  static const _length = Duration(minutes: 10);
  static const _steps = [
    'Stand up. Take your hands off the keyboard.',
    'Leave this room. Leave your phone behind.',
    'Drink a glass of cold water, slowly.',
    'Splash cold water on your face.',
    'Do twenty push-ups or squats.',
    'Open a window, or step outside.',
    'Message someone. It can be about anything.',
    'Name what you feel: bored, lonely, stressed, tired?',
    'Pick one small thing to do next, and set it up.',
    'You are nearly through. Keep breathing.',
  ];

  /// What helps depends on what is underneath.
  static const _for = {
    Feeling.bored: [
      'You need something to do, not something to watch. Stand up.',
      'Pick the smallest job in the room and finish it.',
      'Go for a walk without your phone.',
    ],
    Feeling.lonely: [
      'You want a person, not a picture. Message one now.',
      'Call someone, even for two minutes.',
      'Go where other people are: a shop, a park, the next room.',
    ],
    Feeling.stressed: [
      'Drop your shoulders. Breathe out longer than you breathe in.',
      'Write down the one thing that is worrying you most.',
      'Move hard for one minute: stairs, squats, push-ups.',
    ],
    Feeling.tired: [
      'Your body is asking for sleep. Leave the screen here.',
      'Brush your teeth and turn the lights down.',
      'Lie down in the dark. Nothing else needs you tonight.',
    ],
    Feeling.sad: [
      'It is all right to feel this. You don’t have to numb it.',
      'Tell someone the truth about how today went.',
      'Put on one song, and only listen.',
    ],
    Feeling.curious: [
      'You already know what is there, and how you feel afterwards.',
      'Close this browser tab, then the next one.',
      'Read your reason again, slowly.',
    ],
  };

  Feeling? _feeling;
  int _feltAt = 0;

  /// Advice for the feeling comes first, then the ordinary steps.
  String get _step {
    final minute = _seconds ~/ 60;
    final special = _for[_feeling];
    if (special != null && minute - _feltAt < special.length) {
      return special[minute - _feltAt];
    }
    return _steps[minute.clamp(0, _steps.length - 1)];
  }

  late final _breath = AnimationController(
    vsync: this,
    duration: const Duration(seconds: 10),
  );
  _Stage _stage = _Stage.ready;
  int _seconds = 0;
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    if (widget.startNow) _begin();
  }

  @override
  void dispose() {
    _timer?.cancel();
    _breath.dispose();
    super.dispose();
  }

  void _begin() {
    _stage = _Stage.riding;
    _seconds = 0;
    _feeling = null;
    _breath.repeat();
    _timer?.cancel();
    _timer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (_seconds + 1 >= _length.inSeconds) {
        _finish(_Stage.passed);
      } else {
        setState(() => _seconds++);
      }
    });
  }

  void _finish(_Stage result) {
    _timer?.cancel();
    _breath.stop();
    setState(() => _stage = result);
    unawaited(
      result == _Stage.passed
          ? widget.journey.urgePassed(_feeling)
          : widget.journey.slipped(_feeling),
    );
  }

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Theme(
        data: aegisTheme(Brightness.dark),
        child: Builder(
          builder: (context) => Horizon(
            level: ProtectionLevel.off,
            light: switch (_stage) {
              _Stage.ready || _Stage.slipped => 0.12,
              _Stage.riding => 0.12 + 0.88 * _seconds / _length.inSeconds,
              _Stage.passed => 1,
            },
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 480),
              child: Padding(
                padding: const EdgeInsets.all(36),
                child: switch (_stage) {
                  _Stage.ready => _ready(context),
                  _Stage.riding => _riding(context),
                  _Stage.passed => _message(
                    context,
                    'It passed.',
                    widget.journey.beaten == 1
                        ? 'That is the first one you have beaten. You just proved it can be done.'
                        : 'That is ${widget.journey.beaten} you have beaten. Each one makes the next a little easier to face.',
                  ),
                  _Stage.slipped => _message(
                    context,
                    'Start again from here.',
                    'One slip does not undo the days before it. Your count starts again today, and what you learned stays with you. What led to it? You can close that door below.',
                  ),
                },
              ),
            ),
          ),
        ),
      ),
      const SizedBox(height: 16),
      BlockSiteCard(
        controller: widget.controller,
        title: 'Close the door it came through',
        subtitle: widget.controller.snapshot.policyLocked
            ? 'Block the website that pulled you in. Your lock always lets you block more.'
            : 'Block the website that pulled you in, so it can’t do it again.',
      ),
    ],
  );

  TextStyle? _headline(BuildContext context) => context.text.headlineLarge
      ?.copyWith(fontSize: 42, height: 1.12, letterSpacing: -1.2);

  Widget _body(BuildContext context, String text) => ConstrainedBox(
    constraints: const BoxConstraints(maxWidth: 520),
    child: Text(
      text,
      style: context.text.bodyMedium?.copyWith(
        fontSize: 16,
        height: 1.5,
        color: const Color(0xFFD3D9E8),
      ),
    ),
  );

  Widget _quote(BuildContext context) => widget.journey.reason.isEmpty
      ? const SizedBox.shrink()
      : Padding(
          padding: const EdgeInsets.only(top: 24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 520),
            child: Text(
              '“${widget.journey.reason}”',
              style: context.text.titleLarge?.copyWith(
                fontWeight: FontWeight.w500,
                height: 1.4,
              ),
            ),
          ),
        );

  Widget _ready(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Text('Give it ten minutes.', style: _headline(context)),
      const SizedBox(height: 12),
      _body(
        context,
        'An urge rises, and then it falls, even if you do nothing about it. You don’t have to win forever. Only get through this one.',
      ),
      _quote(context),
      const SizedBox(height: 28),
      FilledButton(
        onPressed: () => setState(_begin),
        child: const Text('Start ten minutes'),
      ),
    ],
  );

  Widget _riding(BuildContext context) {
    final left = _length.inSeconds - _seconds;
    final step = _step;
    final still = MediaQuery.disableAnimationsOf(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Semantics(
                liveRegion: true,
                child: AnimatedSwitcher(
                  duration: context.motion(320),
                  layoutBuilder: (current, previous) => Stack(
                    alignment: Alignment.topLeft,
                    children: [...previous, ?current],
                  ),
                  child: ConstrainedBox(
                    key: ValueKey(step),
                    constraints: const BoxConstraints(maxWidth: 520),
                    child: Text(
                      step,
                      style: _headline(context)?.copyWith(fontSize: 34),
                    ),
                  ),
                ),
              ),
              _quote(context),
              const SizedBox(height: 24),
              Text('What’s behind it?', style: context.text.bodyMedium),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final f in Feeling.values)
                    ChoiceChip(
                      label: Text(f.label),
                      selected: _feeling == f,
                      backgroundColor: const Color(0xFF262B3A),
                      selectedColor: Colors.white,
                      labelStyle: context.text.bodyMedium?.copyWith(
                        fontWeight: FontWeight.w600,
                        color: _feeling == f
                            ? const Color(0xFF0A0C14)
                            : Colors.white,
                      ),
                      onSelected: (on) => setState(() {
                        _feeling = on ? f : null;
                        _feltAt = _seconds ~/ 60;
                      }),
                    ),
                ],
              ),
              const SizedBox(height: 28),
              Wrap(
                spacing: 10,
                runSpacing: 10,
                children: [
                  FilledButton(
                    onPressed: () => _finish(_Stage.passed),
                    child: const Text('It passed'),
                  ),
                  TextButton(
                    style: TextButton.styleFrom(
                      foregroundColor: context.palette.muted,
                    ),
                    onPressed: () => _finish(_Stage.slipped),
                    child: const Text('I slipped'),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(width: 24),
        SizedBox(
          width: 220,
          height: 220,
          child: AnimatedBuilder(
            animation: _breath,
            builder: (context, _) {
              // Four seconds in, six seconds out.
              final t = _breath.value;
              final inhale = t < 0.4;
              final fill = still
                  ? 0.7
                  : inhale
                  ? Curves.easeInOut.transform(t / 0.4)
                  : 1 - Curves.easeInOut.transform((t - 0.4) / 0.6);
              return Stack(
                alignment: Alignment.center,
                children: [
                  Container(
                    width: 120 + 100 * fill,
                    height: 120 + 100 * fill,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: const Color(0xFFFFB482).withValues(alpha: 0.18),
                    ),
                  ),
                  Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        '${left ~/ 60}:${(left % 60).toString().padLeft(2, '0')}',
                        style: context.text.headlineLarge?.copyWith(
                          fontSize: 32,
                          fontFeatures: const [FontFeature.tabularFigures()],
                        ),
                      ),
                      Text(
                        inhale ? 'Breathe in' : 'Breathe out',
                        style: context.text.bodyMedium,
                      ),
                    ],
                  ),
                ],
              );
            },
          ),
        ),
      ],
    );
  }

  Widget _message(BuildContext context, String title, String text) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Text(title, style: _headline(context)),
      const SizedBox(height: 12),
      _body(context, text),
      _quote(context),
      const SizedBox(height: 28),
      FilledButton.icon(
        onPressed: () => setState(_begin),
        icon: const Icon(AegisIcons.wait, size: 18),
        label: const Text('Ten more minutes'),
      ),
    ],
  );
}
