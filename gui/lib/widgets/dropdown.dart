import 'package:flutter/material.dart';
import 'package:nordvpn/theme/dropdown_theme.dart';
import 'package:nordvpn/widgets/dynamic_theme_image.dart';

final class Dropdown<T> extends StatefulWidget {
  final T initialValue;
  final List<DropdownItem<T>> items;
  final void Function(T value) onChanged;
  final bool enabled;
  final bool showError;
  final String? announcementLabel;

  const Dropdown({
    super.key,
    required this.initialValue,
    required this.items,
    required this.onChanged,
    this.enabled = true,
    this.showError = false,
    this.announcementLabel,
  });

  @override
  State<Dropdown> createState() => _DropdownState<T>();
}

class _DropdownState<T> extends State<Dropdown<T>> {
  // current selected value
  late T _value;
  // FocusNode to track focus state for dropdown
  final FocusNode _focusNode = FocusNode();
  final MenuController _menuController = MenuController();
  bool _isFocused = false;

  @override
  void initState() {
    super.initState();

    _value = widget.initialValue;
    _focusNode.addListener(() {
      if (_isFocused != _focusNode.hasFocus) {
        setState(() {
          _isFocused = _focusNode.hasFocus;
        });
      }
    });
  }

  @override
  void dispose() {
    _focusNode.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final dropdownTheme = context.dropdownTheme;

    return LayoutBuilder(
      builder: (context, constraints) => MenuAnchor(
        controller: _menuController,
        childFocusNode: _focusNode,
        crossAxisUnconstrained: false,
        alignmentOffset: Offset(0, dropdownTheme.menuOffset),
        onOpen: () => setState(() {}),
        onClose: () => setState(() {}),
        style: dropdownTheme.menuStyle.copyWith(
          minimumSize: WidgetStatePropertyAll(
            Size(constraints.hasBoundedWidth ? constraints.maxWidth : 0, 0),
          ),
        ),
        menuChildren: _buildMenuItems(dropdownTheme),
        child: _buildTrigger(dropdownTheme),
      ),
    );
  }

  List<Widget> _buildMenuItems(DropdownTheme dropdownTheme) {
    return widget.items.map((e) {
      return MenuItemButton(
        autofocus: e.value == _value,
        onPressed: () => _onChanged(e.value),
        style: dropdownTheme.itemStyle,
        child: Text(
          e.label,
          semanticsLabel: _semanticsLabel(e),
          style: dropdownTheme.textStyle,
          maxLines: 1,
        ),
      );
    }).toList();
  }

  Widget _buildTrigger(DropdownTheme dropdownTheme) {
    final borderRadius = dropdownTheme.borderRadius;
    final selected = widget.items.where((e) => e.value == _value).firstOrNull;

    return DecoratedBox(
      decoration: BoxDecoration(
        color: widget.enabled
            ? dropdownTheme.color
            : dropdownTheme.disabledColor,
        border: Border.all(
          color: _borderColor(dropdownTheme),
          width: dropdownTheme.borderWidth,
        ),
        borderRadius: borderRadius,
      ),
      child: Semantics(
        button: true,
        enabled: widget.enabled,
        expanded: _menuController.isOpen,
        label: _semanticsLabel(selected),
        child: InkWell(
          focusNode: _focusNode,
          onTap: widget.enabled ? _toggleMenu : null,
          focusColor: dropdownTheme.focusBorderColor,
          borderRadius: borderRadius,
          child: ConstrainedBox(
            constraints: BoxConstraints(minHeight: dropdownTheme.height),
            child: Padding(
              padding: dropdownTheme.padding,
              child: Row(
                spacing: dropdownTheme.spacing,
                children: [
                  Expanded(
                    child: ExcludeSemantics(
                      child: Text(
                        selected?.label ?? "",
                        style: widget.enabled
                            ? dropdownTheme.textStyle
                            : dropdownTheme.disabledTextStyle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                  ),
                  SizedBox.square(
                    dimension: dropdownTheme.iconSize,
                    child: DynamicThemeImage(
                      _menuController.isOpen
                          ? "arrow_up.svg"
                          : "arrow_down.svg",
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  String _semanticsLabel(DropdownItem<T>? selected) {
    final value = selected?.label ?? "";
    return widget.announcementLabel == null
        ? value
        : "${widget.announcementLabel} $value";
  }

  Color _borderColor(DropdownTheme dropdownTheme) {
    if (!widget.enabled) return dropdownTheme.disabledBorderColor;
    if (widget.showError) return dropdownTheme.errorBorderColor;
    if (_isFocused || _menuController.isOpen) {
      return dropdownTheme.focusBorderColor;
    }
    return dropdownTheme.borderColor;
  }

  void _toggleMenu() {
    if (_menuController.isOpen) {
      _menuController.close();
    } else {
      _menuController.open();
    }
  }

  void _onChanged(T value) {
    widget.onChanged(value);
    setState(() => _value = value);
  }
}

final class DropdownItem<T> {
  final T value;
  final String label;
  DropdownItem({required this.value, required this.label});
}
