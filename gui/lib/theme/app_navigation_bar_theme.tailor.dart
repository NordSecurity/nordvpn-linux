// coverage:ignore-file
// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'app_navigation_bar_theme.dart';

// **************************************************************************
// TailorAnnotationsGenerator
// **************************************************************************

mixin _$AppNavigationBarThemeTailorMixin
    on ThemeExtension<AppNavigationBarTheme> {
  Color get railBg;
  double get railWidth;
  double get containerWidth;
  double get containerHeight;
  double get betweenIconsGap;
  double get iconsPaddingTop;
  double get defaultIconSize;
  double get activeIconSize;
  BorderRadius get radius;
  Color get selectedItemBg;
  Color get iconColor;
  Color get indicatorColor;

  @override
  AppNavigationBarTheme copyWith({
    Color? railBg,
    double? railWidth,
    double? containerWidth,
    double? containerHeight,
    double? betweenIconsGap,
    double? iconsPaddingTop,
    double? defaultIconSize,
    double? activeIconSize,
    BorderRadius? radius,
    Color? selectedItemBg,
    Color? iconColor,
    Color? indicatorColor,
  }) {
    return AppNavigationBarTheme(
      railBg: railBg ?? this.railBg,
      railWidth: railWidth ?? this.railWidth,
      containerWidth: containerWidth ?? this.containerWidth,
      containerHeight: containerHeight ?? this.containerHeight,
      betweenIconsGap: betweenIconsGap ?? this.betweenIconsGap,
      iconsPaddingTop: iconsPaddingTop ?? this.iconsPaddingTop,
      defaultIconSize: defaultIconSize ?? this.defaultIconSize,
      activeIconSize: activeIconSize ?? this.activeIconSize,
      radius: radius ?? this.radius,
      selectedItemBg: selectedItemBg ?? this.selectedItemBg,
      iconColor: iconColor ?? this.iconColor,
      indicatorColor: indicatorColor ?? this.indicatorColor,
    );
  }

  @override
  AppNavigationBarTheme lerp(
    covariant ThemeExtension<AppNavigationBarTheme>? other,
    double t,
  ) {
    if (other is! AppNavigationBarTheme) return this as AppNavigationBarTheme;
    return AppNavigationBarTheme(
      railBg: Color.lerp(railBg, other.railBg, t)!,
      railWidth: t < 0.5 ? railWidth : other.railWidth,
      containerWidth: t < 0.5 ? containerWidth : other.containerWidth,
      containerHeight: t < 0.5 ? containerHeight : other.containerHeight,
      betweenIconsGap: t < 0.5 ? betweenIconsGap : other.betweenIconsGap,
      iconsPaddingTop: t < 0.5 ? iconsPaddingTop : other.iconsPaddingTop,
      defaultIconSize: t < 0.5 ? defaultIconSize : other.defaultIconSize,
      activeIconSize: t < 0.5 ? activeIconSize : other.activeIconSize,
      radius: t < 0.5 ? radius : other.radius,
      selectedItemBg: Color.lerp(selectedItemBg, other.selectedItemBg, t)!,
      iconColor: Color.lerp(iconColor, other.iconColor, t)!,
      indicatorColor: Color.lerp(indicatorColor, other.indicatorColor, t)!,
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is AppNavigationBarTheme &&
            const DeepCollectionEquality().equals(railBg, other.railBg) &&
            const DeepCollectionEquality().equals(railWidth, other.railWidth) &&
            const DeepCollectionEquality().equals(
              containerWidth,
              other.containerWidth,
            ) &&
            const DeepCollectionEquality().equals(
              containerHeight,
              other.containerHeight,
            ) &&
            const DeepCollectionEquality().equals(
              betweenIconsGap,
              other.betweenIconsGap,
            ) &&
            const DeepCollectionEquality().equals(
              iconsPaddingTop,
              other.iconsPaddingTop,
            ) &&
            const DeepCollectionEquality().equals(
              defaultIconSize,
              other.defaultIconSize,
            ) &&
            const DeepCollectionEquality().equals(
              activeIconSize,
              other.activeIconSize,
            ) &&
            const DeepCollectionEquality().equals(radius, other.radius) &&
            const DeepCollectionEquality().equals(
              selectedItemBg,
              other.selectedItemBg,
            ) &&
            const DeepCollectionEquality().equals(iconColor, other.iconColor) &&
            const DeepCollectionEquality().equals(
              indicatorColor,
              other.indicatorColor,
            ));
  }

  @override
  int get hashCode {
    return Object.hash(
      runtimeType.hashCode,
      const DeepCollectionEquality().hash(railBg),
      const DeepCollectionEquality().hash(railWidth),
      const DeepCollectionEquality().hash(containerWidth),
      const DeepCollectionEquality().hash(containerHeight),
      const DeepCollectionEquality().hash(betweenIconsGap),
      const DeepCollectionEquality().hash(iconsPaddingTop),
      const DeepCollectionEquality().hash(defaultIconSize),
      const DeepCollectionEquality().hash(activeIconSize),
      const DeepCollectionEquality().hash(radius),
      const DeepCollectionEquality().hash(selectedItemBg),
      const DeepCollectionEquality().hash(iconColor),
      const DeepCollectionEquality().hash(indicatorColor),
    );
  }
}

extension AppNavigationBarThemeBuildContextProps on BuildContext {
  AppNavigationBarTheme get appNavigationBarTheme =>
      Theme.of(this).extension<AppNavigationBarTheme>()!;
  Color get railBg => appNavigationBarTheme.railBg;
  double get railWidth => appNavigationBarTheme.railWidth;
  double get containerWidth => appNavigationBarTheme.containerWidth;
  double get containerHeight => appNavigationBarTheme.containerHeight;
  double get betweenIconsGap => appNavigationBarTheme.betweenIconsGap;
  double get iconsPaddingTop => appNavigationBarTheme.iconsPaddingTop;
  double get defaultIconSize => appNavigationBarTheme.defaultIconSize;
  double get activeIconSize => appNavigationBarTheme.activeIconSize;
  BorderRadius get radius => appNavigationBarTheme.radius;
  Color get selectedItemBg => appNavigationBarTheme.selectedItemBg;
  Color get iconColor => appNavigationBarTheme.iconColor;
  Color get indicatorColor => appNavigationBarTheme.indicatorColor;
}
