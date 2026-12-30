package main

import (
	"context"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"maps"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Commands and the terminal use the same CLI validation and profile locking.
type menuAction struct {
	title, hint, cmd string
	fields           []string
}

var actions = []menuAction{
	{"Обзор", "Профиль, подключения и папки", "", nil},
	{"Создать профиль", "Создаёт ключ на этом устройстве. Начните здесь.", "init", nil},
	{"Запустить", "Запустить в фоне. Меню можно закрыть.", "daemon start", nil},
	{"Остановить", "Остановите перед изменением настроек.", "daemon stop", nil},
	{"Перезапустить", "Применить настройки после перезапуска.", "daemon restart", nil},
	{"Автозапуск", "Изменить запуск при следующем входе в ОС.", "autostart", nil},
	{"Значки Finder", "Для macOS. Откройте Ysync Finder.app и разрешите расширение Finder.", "finder", nil},
	{"Добавить папку", "Одинаковое имя на всех устройствах. Ветка необязательна.", "share", []string{"Имя", "Каталог", "Ветка"}},
	{"Подписка", "Заменить выборку одной веткой. Пусто — всё, кроме исключений.", "only", []string{"Имя", "Ветка"}},
	{"Включить путь", "Путь от корня, например media/photos.", "include", []string{"Имя", "Путь"}},
	{"Исключить путь", "Локальные копии останутся на диске.", "exclude", []string{"Имя", "Путь"}},
	{"Политика конфликта", "auto, ask, both или newest. Задайте одинаково на всех узлах.", "policy", []string{"Имя", "Режим"}},
	{"Устройства", "Список доверенных адресов.", "device list", nil},
	{"Доверять устройству", "Добавьте адрес второго устройства. Оно получит доступ ко всем коллекциям.", "device add", []string{"IPv6"}},
	{"Забыть устройство", "Введите адрес для удаления из доверенных.", "device remove", []string{"IPv6"}},
	{"Подключиться", "Сетевой сосед, например tcp://192.168.1.20:9200", "peer add", []string{"URI"}},
	{"Убрать соседа", "Удалить URI из списка подключений.", "peer remove", []string{"URI"}},
	{"Слушать адрес", "Например tcp://192.168.1.20:9200", "listen add", []string{"URI"}},
	{"Убрать слушатель", "Удалить локальный URI.", "listen remove", []string{"URI"}},
	{"Состояние папок", "Сканирование и последние подтверждения.", "status", nil},
	{"Конфликты", "Список нерешённых конфликтов и их ID.", "conflicts", nil},
	{"Разрешить конфликт", "Выберите later, earlier или both.", "resolve", []string{"Имя", "ID", "Ответ"}},
	{"Журналы", "Последние сообщения службы и ошибок.", "logs", nil},
	{"Выход", "Закрыть меню, оставив службу в прежнем состоянии.", "quit", nil},
}

func overview(home string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Профиль\n%s\n\n", home)
	key, e := readKey(home)
	if e != nil {
		return b.String() + "Выберите «Создать профиль».\n" + e.Error()
	}
	fmt.Fprintf(&b, "Мой адрес\n%s\n\n", address(key))
	c, e := load(home)
	if e != nil {
		return b.String() + e.Error()
	}
	fmt.Fprintf(&b, "Папки  ·  %d\n", len(c.Shares))
	for _, k := range slices.Sorted(maps.Keys(c.Shares)) {
		s := c.Shares[k]
		fmt.Fprintf(&b, "%s  /  %s\n%s\n", k, s.Policy, s.Path)
		if len(s.Include) > 0 {
			fmt.Fprintln(&b, "  + "+strings.Join(s.Include, ", "))
		} else {
			fmt.Fprintln(&b, "  + всё")
		}
		if len(s.Exclude) > 0 {
			fmt.Fprintln(&b, "  − "+strings.Join(s.Exclude, ", "))
		}
	}
	fmt.Fprintf(&b, "\nСоседи\n%s\n\nСлушатели\n%s\n", strings.Join(c.Peers, "\n"), strings.Join(c.Listen, "\n"))
	return b.String()
}
func interfaceUI(ctx context.Context, home string) error {
	app := tview.NewApplication().EnableMouse(true).EnablePaste(true)
	orange := tcell.NewRGBColor(255, 128, 0)
	cyan := tcell.NewRGBColor(0, 255, 255)
	list := tview.NewList().ShowSecondaryText(false).SetSelectedTextColor(tcell.ColorBlack).SetSelectedBackgroundColor(cyan)
	list.SetBorder(true).SetTitle(" Настройки ").SetBorderColor(orange)
	panel := tview.NewTextView().SetWrap(true).SetWordWrap(true)
	panel.SetBorder(true).SetBorderPadding(0, 0, 1, 1).SetBorderColor(cyan)
	header := tview.NewTextView().SetDynamicColors(true)
	footer := tview.NewTextView().SetTextColor(cyan).SetText(" ↑↓ выбор   Enter открыть   Tab панель   Esc назад   Q выход")
	hint := tview.NewTextView().SetTextColor(orange)
	body := tview.NewFlex().AddItem(list, 26, 0, true).AddItem(panel, 0, 1, false)
	root := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(header, 1, 0, false).AddItem(body, 0, 1, true).AddItem(hint, 2, 0, false).AddItem(footer, 1, 0, false)
	pages := tview.NewPages().AddPage("main", root, true, true)
	refresh := func() {
		on, e := running(home)
		ds := "остановлен"
		if on {
			ds = "работает"
		}
		if e != nil {
			ds = "ошибка"
		}
		auto, e := autostart(home, "status")
		as := "выкл"
		if auto {
			as = "вкл"
		}
		if e != nil {
			as = "ошибка"
		}
		header.SetText(fmt.Sprintf(" [#ff8000::b]Y S Y N C[-::-]   [aqua]◆[-]  Демон  %s    ·    Автозапуск  %s", ds, as))
	}
	show := func(title, msg string) {
		refresh()
		panel.SetTitle(" " + title + " ")
		panel.SetText(msg).ScrollToBeginning()
	}
	closeForm := func() { pages.RemovePage("form"); app.SetFocus(list) }
	busy := false
	perform := func(a menuAction, args []string) {
		busy = true
		show(a.title, "Выполняется…")
		go func() {
			var msg string
			var err error
			switch args[0] {
			case "daemon":
				msg, err = control(home, args[1])
			case "logs":
				for _, ext := range []string{"out", "err"} {
					p := logPath(ext)
					msg += p + "\n"
					f, e := os.Open(p)
					if e != nil {
						msg += e.Error() + "\n"
						continue
					}
					if st, e := f.Stat(); e == nil {
						buf := make([]byte, 4096)
						n, _ := f.ReadAt(buf, max(0, st.Size()-4096))
						msg += string(buf[:n]) + "\n"
					}
					f.Close()
				}
			default:
				exe, e := os.Executable()
				err = e
				if e == nil {
					b, e := exec.CommandContext(ctx, exe, append([]string{"-home", home}, args...)...).CombinedOutput()
					msg = string(b)
					err = e
				}
			}
			app.QueueUpdateDraw(func() {
				busy = false
				if err != nil {
					msg = fmt.Sprintf("Ошибка · %v\n%s", err, msg)
				} else if msg == "" {
					msg = "Готово\n\n" + overview(home)
				}
				show(a.title, msg)
			})
		}()
	}
	selectItem := func(a menuAction) {
		if busy {
			return
		}
		switch a.cmd {
		case "quit":
			app.Stop()
			return
		case "":
			show("Обзор", overview(home))
			return
		}
		args := strings.Fields(a.cmd)
		toggle := a.cmd == "autostart" || a.cmd == "finder"
		if toggle {
			setting := autostart
			if a.cmd == "finder" {
				setting = finderSetting
			}
			enabled, e := setting(home, "status")
			if e != nil {
				show(a.title, e.Error())
				return
			}
			if enabled {
				args = append(args, "disable")
			} else {
				args = append(args, "enable")
			}
		}
		if len(a.fields) == 0 && !toggle {
			perform(a, args)
			return
		}
		form := tview.NewForm().SetLabelColor(cyan).SetFieldBackgroundColor(tcell.ColorDarkSlateGray).SetButtonBackgroundColor(orange).SetButtonTextColor(tcell.ColorBlack)
		form.SetBorder(true).SetTitle(" " + a.title + " ").SetBorderColor(cyan)
		for _, label := range a.fields {
			form.AddInputField(label+" ", "", 0, nil, nil)
		}
		submit := "Применить"
		if toggle {
			submit = "Включить"
			if args[1] == "disable" {
				submit = "Выключить"
			}
		}
		form.AddButton(submit, func() {
			for i, label := range a.fields {
				v := form.GetFormItem(i).(*tview.InputField).GetText()
				if v == "" && label == "Ветка" {
					continue
				}
				if strings.TrimSpace(v) == "" {
					form.SetFocus(i)
					return
				}
				args = append(args, v)
			}
			closeForm()
			perform(a, args)
		}).AddButton("Отмена", closeForm).SetCancelFunc(closeForm)
		modal := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(form, 6+2*len(a.fields), 0, true).AddItem(nil, 0, 1, false)
		pages.AddPage("form", tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(modal, 0, 10, true).AddItem(nil, 0, 1, false), true, true)
		app.SetFocus(form)
	}
	var visible []menuAction
	for _, a := range actions {
		if a.cmd == "finder" && runtime.GOOS != "darwin" {
			continue
		}
		visible = append(visible, a)
		list.AddItem(a.title, "", 0, func() { selectItem(a) })
	}
	list.SetChangedFunc(func(i int, _ string, _ string, _ rune) { hint.SetText(" " + visible[i].hint) })
	list.SetCurrentItem(0)
	app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if name, _ := pages.GetFrontPage(); name != "main" {
			return ev
		}
		switch {
		case ev.Key() == tcell.KeyTab:
			if list.HasFocus() {
				app.SetFocus(panel)
			} else {
				app.SetFocus(list)
			}
			return nil
		case ev.Key() == tcell.KeyEsc:
			app.SetFocus(list)
			show("Обзор", overview(home))
			return nil
		case ev.Rune() == 'q' || ev.Rune() == 'Q':
			if !busy {
				app.Stop()
			}
			return nil
		}
		return ev
	})
	show("Обзор", overview(home))
	uiCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-uiCtx.Done():
				if ctx.Err() != nil {
					app.Stop()
				}
				return
			case <-tick.C:
				app.QueueUpdateDraw(refresh)
			}
		}
	}()
	return app.SetRoot(pages, true).SetFocus(list).Run()
}
