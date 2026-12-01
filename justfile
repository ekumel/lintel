set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

in_nix_shell := env("IN_NIX_SHELL", "")
nix := if in_nix_shell == "" { "nix develop --command" } else { "" }

# 列出可用命令与常用入口。
help:
    @just --list
    @echo ""
    @echo "常用：just run        构建 debug 并启动外壳"
    @echo "      just check      格式 + 静态检查 + 测试 + 文档"
    @echo "      just nix-build  验证 Nix 包"
    @echo "      just screenshot 用 grim 截取当前桌面到 docs/screenshots/main.png"
    @echo "      宿主调用：nix develop --command just <recipe>"

# 构建调试版 bin/lintel。
build:
    {{nix}} just _build debug

# 构建优化版 bin/lintel。
release:
    {{nix}} just _build release

# 构建调试版并在 Wayland 上运行。
run *args:
    {{nix}} just _run debug {{args}}

# 构建发布版并运行。
run-release *args:
    {{nix}} just _run release {{args}}

# 运行 Go 测试。
test:
    {{nix}} just _test

# 原地格式化所有 Go 文件。
fmt:
    {{nix}} just _fmt

# 若有文件未格式化则失败。
fmt-check:
    {{nix}} just _fmt_check

# 运行 go vet。
lint:
    {{nix}} just _lint

# 格式、vet、测试与文档一致性检查。
check: fmt-check lint test docs-check

# 验证 Nix 包可以构建。
nix-build:
    nix build .#default

# 删除构建产物。
clean:
    rm -rf bin build

_build profile:
    @mkdir -p bin
    @if [ "{{profile}}" = "release" ]; then \
        CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/lintel ./cmd/lintel; \
    else \
        CGO_ENABLED=0 go build -gcflags "all=-N -l" -o bin/lintel ./cmd/lintel; \
    fi
    @echo "已构建 bin/lintel（{{profile}}）"

_run profile *args: (_build profile)
    @bash -c 'export GTK_USE_PORTAL=1 GDK_BACKEND=wayland; exec ./bin/lintel {{args}}'

_test:
    CGO_ENABLED=0 go test ./...

_fmt:
    gofmt -w cmd internal

_fmt_check:
    @out="$(gofmt -l cmd internal)"; if [ -n "$out" ]; then echo "需要 gofmt："; echo "$out"; exit 1; fi

_lint:
    CGO_ENABLED=0 go vet ./...

# 显示文档入口。
docs:
    @if [ ! -f docs/CURRENT.md ]; then echo "本仓库不包含内部工作流文档（docs/）。"; exit 0; fi
    @echo "docs/INDEX.md"
    @echo "current: $(cat docs/CURRENT.md)"
    @echo "version: docs/versions/$(cat docs/CURRENT.md)/"

# 检查文档约束与版本一致性。
docs-check:
    #!/usr/bin/env bash
    set -uo pipefail
    fail=0
    err() { echo "✗ $*" >&2; fail=$((fail + 1)); }

    # 公开仓库不含内部工作流文档；没有 docs/ 时跳过这项检查。
    if [[ ! -f docs/CURRENT.md ]]; then
      echo "✓ 未找到 docs/（内部工作流文档），跳过文档检查"
      exit 0
    fi

    current="$(tr -d '[:space:]' < docs/CURRENT.md)"
    if [[ ! "$current" =~ ^v[0-9]+\.[0-9]+\.[0-9]+-[a-z0-9-]+$ ]]; then
      err "docs/CURRENT.md 必须是单行版本号，现在是 '$current'"
      exit 1
    fi
    dir="docs/versions/$current"
    if [[ ! -d "$dir" ]]; then
      err "当前版本目录不存在：$dir"
      exit 1
    fi
    for f in REQUIREMENTS.md DESIGN.md PLAN.md meta.yaml CHANGELOG.md; do
      [[ -f "$dir/$f" ]] || err "$current 缺少 $f"
    done
    grep -q "^slug: $current$" "$dir/meta.yaml" || err "meta.yaml 的 slug 不是 $current"
    status="$(sed -n 's/^status:[[:space:]]*//p' "$dir/meta.yaml" | head -n1)"
    case "$status" in
      planned|in_progress|shipped) ;;
      *) err "meta.yaml 的 status 非法：'$status'" ;;
    esac

    version="${current#v}"
    grep -q "\"version\": \"$version\"" mygo.json || err "mygo.json 的 version 不是 $version"
    grep -q "var appVersion = \"$version\"" cmd/lintel/main.go || err "cmd/lintel/main.go 的 appVersion 不是 $version"
    grep -q "version = \"$version\"" flake.nix || err "flake.nix 的 version 不是 $version"
    grep -q "$current" docs/INDEX.md || err "docs/INDEX.md 未登记 $current"
    grep -q "$current" docs/CURRENT.md || err "docs/CURRENT.md 未指向 $current"

    [[ -f docs/screenshots/main.png ]] || err "缺少截图 docs/screenshots/main.png（运行 just screenshot）"

    if [[ $fail -ne 0 ]]; then
      echo "✗ 文档检查失败：$fail 处" >&2
      exit 1
    fi
    echo "✓ 文档检查通过（$current，$status）"

# 截取整个 Wayland 输出；layer surface 会合成到截图中。
screenshot:
    @mkdir -p docs/screenshots
    grim docs/screenshots/main.png
    @echo "wrote docs/screenshots/main.png"

# 从模板创建新版本目录。
new-version slug:
    #!/usr/bin/env bash
    set -euo pipefail
    slug="{{slug}}"
    if [[ ! "$slug" =~ ^v[0-9]+\.[0-9]+\.[0-9]+-[a-z0-9-]+$ ]]; then
      echo "版本 slug 必须形如 v0.2.0-slug（小写字母、数字、连字符）" >&2
      exit 1
    fi
    dir="docs/versions/$slug"
    if [[ -e "$dir" ]]; then
      echo "$dir 已存在" >&2
      exit 1
    fi
    mkdir -p "$dir"
    cp docs/_templates/meta.tpl.yaml "$dir/meta.yaml"
    cp docs/_templates/requirements.tpl.md "$dir/REQUIREMENTS.md"
    cp docs/_templates/design.tpl.md "$dir/DESIGN.md"
    cp docs/_templates/plan.tpl.md "$dir/PLAN.md"
    cp docs/_templates/changelog.tpl.md "$dir/CHANGELOG.md"
    sed -i "s/vX\.Y\.Z-slug/$slug/g; s/<版本号>/$slug/g" "$dir"/*.md "$dir/meta.yaml"
    echo "已创建 $dir"
    echo "下一步：填写 meta.yaml，并登记到 docs/INDEX.md 与 docs/CURRENT.md"
