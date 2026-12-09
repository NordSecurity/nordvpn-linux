import 'package:flutter/material.dart';
import 'package:nordvpn/theme/app_navigation_bar_theme.dart';
import 'package:nordvpn/widgets/dynamic_theme_image.dart';

const _indicatorElementId = "bubble";

final class AppNavigationBar extends StatelessWidget {
  final List<Widget> items;

  const AppNavigationBar({super.key, required this.items});

  @override
  Widget build(BuildContext context) {
    final theme = context.appNavigationBarTheme;
    final textScaler = MediaQuery.textScalerOf(context);

    return Padding(
      padding: EdgeInsets.only(top: theme.iconsPaddingTop),
      child: Container(
        width: textScaler.scale(theme.railWidth),
        color: theme.railBg,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.center,
          spacing: textScaler.scale(theme.betweenIconsGap),
          children: items,
        ),
      ),
    );
  }
}

final class AppNavigationBarItem extends StatefulWidget {
  final String icon;
  final bool selected;
  final String label;
  final VoidCallback onClick;

  const AppNavigationBarItem({
    super.key,
    required this.icon,
    required this.selected,
    required this.label,
    required this.onClick,
  });

  @override
  State<AppNavigationBarItem> createState() => _AppNavigationBarItemState();
}

final class _AppNavigationBarItemState extends State<AppNavigationBarItem> {
  bool _hovered = false;
  bool _focused = false;

  late final Map<Type, Action<Intent>> _actions = <Type, Action<Intent>>{
    ActivateIntent: CallbackAction<ActivateIntent>(
      onInvoke: (_) {
        widget.onClick();
        return null;
      },
    ),
  };

  @override
  Widget build(BuildContext context) {
    final theme = context.appNavigationBarTheme;
    final textScaler = MediaQuery.textScalerOf(context);
    final highlighted = _hovered || _focused;
    final active = widget.selected || highlighted;
    final iconSize = highlighted && !widget.selected
        ? theme.activeIconSize
        : theme.defaultIconSize;

    return MergeSemantics(
      child: Semantics(
        button: true,
        enabled: true,
        selected: widget.selected,
        label: widget.label,
        child: FocusableActionDetector(
          actions: _actions,
          mouseCursor: SystemMouseCursors.click,
          onShowHoverHighlight: (value) => setState(() => _hovered = value),
          onShowFocusHighlight: (value) => setState(() => _focused = value),
          child: GestureDetector(
            onTap: widget.onClick,
            child: Container(
              width: textScaler.scale(theme.containerWidth),
              height: textScaler.scale(theme.containerHeight),
              decoration: active
                  ? BoxDecoration(
                      color: theme.selectedItemBg,
                      borderRadius: theme.radius,
                    )
                  : null,
              child: Center(
                child: ExcludeSemantics(
                  child: SizedBox(
                    width: iconSize,
                    height: iconSize,
                    child: DynamicThemeImage(
                      widget.icon,
                      elementColors: {
                        _indicatorElementId: theme.indicatorColor,
                      },
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
