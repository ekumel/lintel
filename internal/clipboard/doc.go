// Package clipboard keeps an in-memory history of the Wayland clipboard,
// reading it through ext_data_control_v1, and serves the lintel clipboard CLI
// over a Unix socket in the runtime directory.
package clipboard
