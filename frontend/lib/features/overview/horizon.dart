import 'package:flutter/material.dart';

import '../../core/backend/protection_state.dart';
import '../../design/theme.dart';

/// How much daylight a state earns. Full light is only for confirmed filtering.
double horizonLight(ProtectionLevel level) => switch (level) {
  ProtectionLevel.on => 1,
  ProtectionLevel.attention => 0.4,
  ProtectionLevel.off || ProtectionLevel.unavailable => 0,
};

/// First light over the edge of the world: night when nothing is filtered,
/// dawn when protection is confirmed. Both scenes are finished artwork from
/// tool/render_scene.py, so a change costs only a cross-fade.
class Horizon extends StatelessWidget {
  const Horizon({
    super.key,
    required this.level,
    required this.child,
    this.light,
  });
  final ProtectionLevel level;

  /// Replaces the light that [level] earns.
  final double? light;
  final Widget child;

  static const night = AssetImage('assets/scene/night.jpg');
  static const dawn = AssetImage('assets/scene/dawn.jpg');

  Widget _scene(AssetImage image, double opacity) => Image(
    image: image,
    fit: BoxFit.cover,
    alignment: const Alignment(0.6, 0.1),
    filterQuality: FilterQuality.medium,
    gaplessPlayback: true,
    excludeFromSemantics: true,
    opacity: AlwaysStoppedAnimation(opacity),
  );

  @override
  Widget build(BuildContext context) => ClipRRect(
    borderRadius: const BorderRadius.all(Radius.circular(24)),
    child: ColoredBox(
      color: const Color(0xFF0A0F1D),
      child: Stack(
        fit: StackFit.passthrough,
        children: [
          Positioned.fill(
            child: RepaintBoundary(
              child: TweenAnimationBuilder<double>(
                tween: Tween(end: light ?? horizonLight(level)),
                duration: context.motion(1400),
                curve: Curves.easeOutQuart,
                builder: (context, light, _) => Stack(
                  fit: StackFit.expand,
                  children: [
                    if (light < 1) _scene(night, 1),
                    _scene(dawn, light),
                  ],
                ),
              ),
            ),
          ),
          child,
        ],
      ),
    ),
  );
}
