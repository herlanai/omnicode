# Application conventions

- Preserve omnicode's pre-migration UI style: layout, colors, typography, spacing, borders, radii, and control appearance. Framework migration must not redesign the interface. Use existing screenshots and original application styling as the baseline.
- Keep omnicode's native omnigo UI minimal, using icon buttons with tooltips for toolbar actions.
- If omnigo lacks a capability needed to preserve appearance or behavior, implement it in the adjacent omnigo project through public APIs; do not simplify the product UI to fit framework limitations.
- Main and app-owned child windows (settings, diff review, and document preview) use omnigo Go content windows with a hidden title bar and `WindowButtons: &omnigo.WindowButtonLayout{Left: 12, Top: 11}`, unless the user explicitly requests another style. Platform-specific dialogs and utility windows are exempt.
- Custom title bars reserve the framework's native system-control area and provide a draggable blank region without blocking toolbar controls.
- All components use omnigo public APIs. Application-owned compositions may bridge the application's state to native controls; do not copy another framework or reintroduce a legacy framework dependency.
- Validate UI migrations through the real window event path as well as the control surface: titlebar buttons must remain clickable, secondary clicks must open the correct menu, and keyboard focus must survive menus. A successful build, screenshot, or visibility flag alone is insufficient.
- Check long documents, long history lists, multiple window widths, and actual input/send flows. Preserve visible bounds, icon alignment, selected states, scrolling, shortcuts, and text selection; keep regression tests for discovered failures.
- After each change, run appropriate checks and produce a fresh macOS DMG installer including its app icon and an Applications shortcut. Deliver the DMG, not a ZIP archive.
