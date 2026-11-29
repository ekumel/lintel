# lintel

我使用 vibe coding，项目还在开发中。

面向 [niri](https://github.com/YaLTeR/niri) 的 Wayland 桌面外壳，用 Go 与
[MyGo](https://github.com/egoist/mygo) 编写，风格是md3 expressive。

## 功能

- 贴边条栏，可放在屏幕四边，宽度、边距、圆角、阴影与自动隐藏可调
- 内置挂件：工作区、时钟、控制中心（Wi-Fi、蓝牙、音量、亮度）与设置入口
- 可平铺的设置窗口：外观、配色、条栏、挂件、壁纸与界面动效
- wlr-layer-shell 壁纸层：图片、动图与视频，可从壁纸取色（matugen）
- Material 3 Expressive 配色与弹簧动效

## 运行

```sh
just run                       # 在 niri 会话里构建并启动
just build                     # 只构建到 bin/lintel
nix run github:ekumel/lintel   # 或者直接用 flake 运行
```

需要 niri、GTK 3 与 gtk-layer-shell；`wpctl`、`nmcli`、`bluetoothctl`、
`brightnessctl`、`matugen`、`ffmpeg` 都是可选的，缺了只是少相应功能。

## 许可

MIT
