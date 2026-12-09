import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:nordvpn/theme/input_theme.dart';
import 'package:nordvpn/theme/interactive_list_view_theme.dart';
import 'package:nordvpn/widgets/dynamic_theme_image.dart';
import 'package:searchable_listview/searchable_listview.dart';
import 'package:nordvpn/i18n/strings.g.dart';

// A list with a text field to support filtering the items
final class InteractiveListView extends StatefulWidget {
  final String? searchHintText;
  // This will be displayed inside the text field before the text
  final Widget? leadingWidget;

  // the error widget when a search and no results are found
  final Widget noResultsFoundWidget;
  final bool showEmptyListAtStartup;
  final List<dynamic> items;
  final Widget Function(BuildContext context, dynamic item) itemBuilder;
  final List<dynamic> Function(String query, List<dynamic> items) filter;
  final TextEditingController? searchTextController;
  final int beginSearchAfter;

  const InteractiveListView({
    super.key,
    this.searchHintText,
    this.leadingWidget,
    required this.items,
    required this.itemBuilder,
    required this.filter,
    required this.noResultsFoundWidget,
    required this.showEmptyListAtStartup,
    this.searchTextController,
    required this.beginSearchAfter,
  });

  @override
  State<InteractiveListView> createState() => _InteractiveListViewState();
}

class _InteractiveListViewState extends State<InteractiveListView> {
  final _searchController = TextEditingController();
  final _searchFieldNodeFocus = FocusNode();
  String _lastAnnouncedQuery = '';
  Timer? _announcementTimer;

  String _cachedQuery = '';
  List<dynamic> _cachedFilteredResults = const [];

  TextEditingController get _activeController =>
      widget.searchTextController ?? _searchController;

  @override
  void initState() {
    super.initState();
    assert(widget.beginSearchAfter >= 1);
    _activeController.addListener(_onQueryChanged);
  }

  @override
  void dispose() {
    _announcementTimer?.cancel();
    _activeController.removeListener(_onQueryChanged);
    _searchController.dispose();
    _searchFieldNodeFocus.dispose();
    super.dispose();
  }

  List<dynamic> _getFilteredResults(String query) {
    if (query != _cachedQuery) {
      _cachedQuery = query;
      if (query.isEmpty || query.length < widget.beginSearchAfter) {
        _cachedFilteredResults = widget.items;
      } else {
        _cachedFilteredResults = widget.filter(query, widget.items);
      }
    }
    return _cachedFilteredResults;
  }

  void _onQueryChanged() {
    if (!mounted) return;

    final query = _activeController.text;

    if (query.isEmpty || query.length < widget.beginSearchAfter) {
      _lastAnnouncedQuery = '';
      _announcementTimer?.cancel();
      setState(() {});
      return;
    }

    final filteredResults = _getFilteredResults(query);

    if (filteredResults.isEmpty && query != _lastAnnouncedQuery) {
      // Cancel any pending announcement before scheduling a new one
      _announcementTimer?.cancel();

      // Debounce: only announce if user stops typing for 300ms
      _announcementTimer = Timer(const Duration(milliseconds: 300), () {
        if (mounted && _activeController.text == query) {
          _lastAnnouncedQuery = query;
          _announceNoResults(query);
        }
      });
    }

    setState(() {});
  }

  void _announceNoResults(String query) {
    final message = t.ui.noResultsFor(searchStr: query);
    unawaited(
      SemanticsService.sendAnnouncement(
        View.of(context),
        message,
        Directionality.of(context),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final listView = _buildSearchableList(context);
    _searchFieldNodeFocus.requestFocus();
    return Focus(
      canRequestFocus: false,
      skipTraversal: true,
      includeSemantics: false,
      onKeyEvent: _onKeyEvent,
      child: listView,
    );
  }

  KeyEventResult _onKeyEvent(FocusNode node, KeyEvent event) {
    if (event is KeyDownEvent &&
        event.logicalKey == LogicalKeyboardKey.escape &&
        _searchFieldNodeFocus.hasPrimaryFocus &&
        _activeController.text.isNotEmpty) {
      _activeController.clear();
      return KeyEventResult.handled;
    }
    return KeyEventResult.ignored;
  }

  Widget _buildSearchableList(BuildContext context) {
    var initialItems = widget.items;
    if (widget.showEmptyListAtStartup) {
      initialItems = [];
    }

    final theme = context.interactiveListViewTheme;
    final leadingWidget = widget.leadingWidget;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            if (leadingWidget != null) ...[
              SizedBox.square(
                dimension: theme.leadingWidgetSize,
                child: leadingWidget,
              ),
              SizedBox(width: theme.leadingWidgetGap),
            ],
            Expanded(child: _buildSearchField(context, theme)),
          ],
        ),
        Expanded(
          child: SearchableList<dynamic>(
            focusNode: _searchFieldNodeFocus,
            searchTextController: _activeController,
            showSearchField: false,
            itemBuilder: (item) => widget.itemBuilder(context, item),
            initialList: initialItems,
            filter: (query) => _getFilteredResults(query),
            emptyWidget: _emptyResultsWidget(),
            listViewPadding: EdgeInsets.only(top: theme.verticalSpaceSmall),
            closeKeyboardWhenScrolling: true,
          ),
        ),
      ],
    );
  }

  Widget _buildSearchField(
    BuildContext context,
    InteractiveListViewTheme theme,
  ) {
    final borderColor = _hasNoResults() ? theme.errorBorderColor : null;
    final hasQuery = _activeController.text.isNotEmpty;
    final padding = theme.contentPadding;
    final hintText = widget.searchHintText;

    return Stack(
      children: [
        Semantics(
          label: widget.searchHintText,
          child: TextField(
            controller: _activeController,
            focusNode: _searchFieldNodeFocus,
            style: theme.textStyle,
            maxLines: 1,
            decoration: InputDecoration(
              enabledBorder: OutlineInputBorder(
                borderRadius: theme.borderRadius,
                borderSide: BorderSide(
                  color: borderColor ?? theme.borderColor,
                  width: theme.borderWidth,
                ),
              ),
              focusedBorder: OutlineInputBorder(
                borderRadius: theme.borderRadius,
                borderSide: BorderSide(
                  color: borderColor ?? theme.focusBorderColor,
                  width: theme.borderWidth,
                ),
              ),
              contentPadding: EdgeInsetsDirectional.only(
                start: padding.left,
                top: padding.top,
                bottom: padding.bottom,
                end: hasQuery
                    ? theme.clearButtonEndPadding +
                          theme.clearButtonSize +
                          theme.clearButtonGap
                    : padding.right,
              ),
              visualDensity: VisualDensity.standard,
              hint: hintText == null
                  ? null
                  : ExcludeSemantics(
                      child: Text(
                        hintText,
                        style: theme.textStyle.copyWith(
                          color: Theme.of(
                            context,
                          ).inputDecorationTheme.hintStyle?.color,
                        ),
                      ),
                    ),
            ),
          ),
        ),
        if (hasQuery)
          PositionedDirectional(
            end: theme.clearButtonEndPadding,
            top: 0,
            bottom: 0,
            child: Center(child: _buildClearIcon(context.inputTheme, theme)),
          ),
      ],
    );
  }

  bool _hasNoResults() {
    final query = _activeController.text;
    return query.length >= widget.beginSearchAfter &&
        _getFilteredResults(query).isEmpty;
  }

  Widget _buildClearIcon(
    InputTheme inputTheme,
    InteractiveListViewTheme theme,
  ) {
    return IconButton(
      padding: EdgeInsets.zero,
      constraints: BoxConstraints.tightFor(
        width: theme.clearButtonSize,
        height: theme.clearButtonSize,
      ),
      color: inputTheme.icon.color,
      icon: Semantics(
        label: t.a11y.clear,
        child: DynamicThemeImage("close_16px.svg"),
      ),
      onPressed: _activeController.clear,
    );
  }

  Widget _emptyResultsWidget() {
    final controller = widget.searchTextController ?? _searchController;
    if ((widget.showEmptyListAtStartup) &&
        (controller.text.length < widget.beginSearchAfter)) {
      return const SizedBox.shrink();
    }
    return widget.noResultsFoundWidget;
  }
}
