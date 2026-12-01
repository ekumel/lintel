package clipboard

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

// RunCLI handles "lintel clipboard ..." before the GUI starts. It returns the
// process exit code and whether the arguments were a CLI invocation.
func RunCLI(args []string) (int, bool) {
	if len(args) == 0 || args[0] != "clipboard" {
		return 0, false
	}
	rest := args[1:]
	if len(rest) == 0 || rest[0] == "help" || rest[0] == "--help" || rest[0] == "-h" {
		cliUsage(os.Stdout)
		return 0, true
	}
	switch rest[0] {
	case "list":
		return cliList(rest[1:], false), true
	case "search":
		return cliList(rest[1:], true), true
	case "get":
		return cliGet(rest[1:]), true
	case "copy":
		return cliCopy(rest[1:]), true
	case "paste":
		return cliPaste(rest[1:]), true
	case "delete":
		return cliDelete(rest[1:]), true
	case "clear":
		return cliClear(rest[1:]), true
	case "status":
		return cliStatus(rest[1:]), true
	case "watch":
		return cliWatch(rest[1:]), true
	case "panel":
		return cliPanel(rest[1:]), true
	default:
		fmt.Fprintf(os.Stderr, "lintel clipboard: 未知子命令 %q\n\n", rest[0])
		cliUsage(os.Stderr)
		return 2, true
	}
}

func cliUsage(w io.Writer) {
	fmt.Fprint(w, `用法: lintel clipboard <命令> [选项]

命令:
  list      列出剪贴板历史
  search    搜索历史（需要关键词）
  get       输出原始条目内容
  copy      复制文本（无参数时读 stdin）
  paste     把历史条目写回剪贴板
  delete    删除一条历史
  clear     清空历史
  status    显示服务状态
  watch     持续输出新条目
  panel     打开浮窗面板

常用选项:
  --json          JSON 输出
  --limit N       最多返回 N 条
  --offset N      跳过前 N 条
  --type MIME     copy 使用的 MIME 类型
  --id ID         指定条目 ID

退出码: 0 成功, 1 运行错误, 2 用法错误, 3 服务未运行/不可用
`)
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("lintel clipboard "+name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func cliConnect() (*Client, int) {
	c, err := Dial()
	if err == nil {
		return c, 0
	}
	if IsUnavailable(err) {
		fmt.Fprintln(os.Stderr, "lintel 未运行（剪贴板服务不可用）")
		return nil, 3
	}
	fmt.Fprintf(os.Stderr, "连接剪贴板服务失败: %v\n", err)
	return nil, 1
}

func cliList(args []string, search bool) int {
	fs := newFlagSet("list")
	jsonOut := fs.Bool("json", false, "JSON 输出")
	limit := fs.Int("limit", 100, "最大条数")
	offset := fs.Int("offset", 0, "跳过条数")
	query := fs.String("query", "", "过滤关键词")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	q := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if search {
		if q == "" {
			fmt.Fprintln(os.Stderr, "search 需要关键词")
			return 2
		}
	} else if q == "" {
		q = *query
	}
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	method := "clipboard.list"
	if search {
		method = "clipboard.search"
	}
	var res listResult
	if err := c.Call(method, ListParams{Limit: *limit, Offset: *offset, Query: q}, &res); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	if *jsonOut {
		return writeJSON(map[string]any{"schemaVersion": APIVersion, "entries": res.Entries, "count": res.Count})
	}
	if len(res.Entries) == 0 {
		fmt.Fprintln(os.Stdout, "（没有条目）")
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\t类型\t大小\t时间\t预览")
	for _, e := range res.Entries {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", e.ID, string(e.Kind), FormatSize(e.Size), e.Created.Local().Format("01-02 15:04"), oneLine(e.Preview))
	}
	_ = tw.Flush()
	return 0
}

func cliGet(args []string) int {
	fs := newFlagSet("get")
	jsonOut := fs.Bool("json", false, "JSON 输出")
	id := fs.Uint64("id", 0, "条目 ID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *id == 0 && fs.NArg() > 0 {
		_, _ = fmt.Sscanf(fs.Arg(0), "%d", id)
	}
	if *id == 0 {
		fmt.Fprintln(os.Stderr, "get 需要 --id")
		return 2
	}
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	var res entryResult
	if err := c.Call("clipboard.get", idParams{ID: *id}, &res); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	if *jsonOut {
		return writeJSON(map[string]any{"schemaVersion": APIVersion, "entry": res.Entry})
	}
	_, err := os.Stdout.Write(res.Entry.Data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	return 0
}

func cliCopy(args []string) int {
	fs := newFlagSet("copy")
	mime := fs.String("type", "text/plain;charset=utf-8", "MIME 类型")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var data []byte
	if fs.NArg() > 0 {
		data = []byte(strings.Join(fs.Args(), " "))
	} else {
		var err error
		data, err = io.ReadAll(io.LimitReader(os.Stdin, 8<<20))
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取 stdin 失败: %v\n", err)
			return 1
		}
	}
	if len(data) == 0 {
		fmt.Fprintln(os.Stderr, "没有可复制的内容")
		return 2
	}
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	var res map[string]any
	if err := c.Call("clipboard.copy", copyParams{Text: string(data), MIME: *mime}, &res); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "已复制")
	return 0
}

func cliPaste(args []string) int {
	fs := newFlagSet("paste")
	id := fs.Uint64("id", 0, "条目 ID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *id == 0 && fs.NArg() > 0 {
		_, _ = fmt.Sscanf(fs.Arg(0), "%d", id)
	}
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	if *id == 0 {
		var lr listResult
		if err := c.Call("clipboard.list", ListParams{Limit: 1}, &lr); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		if len(lr.Entries) == 0 {
			fmt.Fprintln(os.Stderr, "剪贴板历史为空")
			return 1
		}
		*id = lr.Entries[0].ID
	}
	var res entryResult
	if err := c.Call("clipboard.paste", idParams{ID: *id}, &res); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "已写回剪贴板")
	return 0
}

func cliDelete(args []string) int {
	fs := newFlagSet("delete")
	id := fs.Uint64("id", 0, "条目 ID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *id == 0 && fs.NArg() > 0 {
		_, _ = fmt.Sscanf(fs.Arg(0), "%d", id)
	}
	if *id == 0 {
		fmt.Fprintln(os.Stderr, "delete 需要 --id")
		return 2
	}
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	if err := c.Call("clipboard.delete", idParams{ID: *id}, nil); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "已删除")
	return 0
}

func cliClear(args []string) int {
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	if err := c.Call("clipboard.clear", nil, nil); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "已清空")
	return 0
}

func cliStatus(args []string) int {
	fs := newFlagSet("status")
	jsonOut := fs.Bool("json", false, "JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	var res StatusResult
	if err := c.Call("clipboard.status", nil, &res); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	if *jsonOut {
		return writeJSON(res)
	}
	state := "可用"
	if !res.Available {
		state = "不可用"
		if res.Error != "" {
			state += "（" + res.Error + "）"
		}
	}
	fmt.Fprintf(os.Stdout, "剪贴板服务: %s\n条目: %d\n占用: %s\nsocket: %s\n", state, res.Count, FormatSize(int(res.Bytes)), res.Socket)
	if !res.Available {
		return 3
	}
	return 0
}

func cliPanel(args []string) int {
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	if err := c.Call("clipboard.panel", nil, nil); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 3
	}
	return 0
}

func cliWatch(args []string) int {
	fs := newFlagSet("watch")
	jsonOut := fs.Bool("json", false, "JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	c, code := cliConnect()
	if c == nil {
		return code
	}
	defer c.Close()
	ch, cancel, err := c.Watch()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	defer cancel()
	for msg := range ch {
		if msg.Event == "closed" {
			return 0
		}
		if msg.Entry == nil {
			continue
		}
		if *jsonOut {
			if code := writeJSON(msg); code != 0 {
				return code
			}
			continue
		}
		fmt.Fprintf(os.Stdout, "%d\t%s\t%s\t%s\n", msg.Entry.ID, string(msg.Entry.Kind), FormatSize(msg.Entry.Size), oneLine(msg.Entry.Preview))
	}
	return 0
}

func writeJSON(v any) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	return 0
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	return s
}
