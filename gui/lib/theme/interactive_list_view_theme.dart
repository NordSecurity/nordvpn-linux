import 'package:flutter/material.dart';
import 'package:theme_tailor_annotation/theme_tailor_annotation.dart';

part 'interactive_list_view_theme.tailor.dart';

@tailorMixin
final class InteractiveListViewTheme
    extends ThemeExtension<InteractiveListViewTheme>
    with _$InteractiveListViewThemeTailorMixin {
  @override
  final BorderRadius borderRadius;

  @override
  final Color borderColor;

  @override
  final Color focusBorderColor;

  @override
  final Color errorBorderColor;

  @override
  final double borderWidth;

  @override
  final double verticalSpaceSmall;

  @override
  final EdgeInsets contentPadding;

  @override
  final TextStyle textStyle;

  @override
  final double clearButtonSize;

  @override
  final double clearButtonEndPadding;

  @override
  final double clearButtonGap;

  @override
  final double leadingWidgetSize;

  @override
  final double leadingWidgetGap;

  InteractiveListViewTheme({
    required this.borderRadius,
    required this.borderColor,
    required this.focusBorderColor,
    required this.errorBorderColor,
    required this.borderWidth,
    required this.verticalSpaceSmall,
    required this.contentPadding,
    required this.textStyle,
    required this.clearButtonSize,
    required this.clearButtonEndPadding,
    required this.clearButtonGap,
    required this.leadingWidgetSize,
    required this.leadingWidgetGap,
  });
}
