package ui

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
)

func RunStatusView(a *app.App) error {
	rec, err := pickInstance(a, "选择要查看状态的实例")
	if err != nil {
		return err
	}
	if rec == nil {
		fmt.Println(warnStyle.Render("暂无已配置实例"))
		return nil
	}
	PrintInstanceStatus(a, rec)
	return nil
}

func RunManageView(a *app.App) error {
	rec, err := pickInstance(a, "选择要管理的实例")
	if err != nil {
		return err
	}
	if rec == nil {
		fmt.Println(warnStyle.Render("暂无已配置实例"))
		waitEnter()
		return nil
	}

	for {
		rec, err = a.Store.Load(rec.Meta.Name)
		if err != nil {
			return nil
		}

		options := []huh.Option[string]{
			huh.NewOption("修改配置", "edit"),
			huh.NewOption("WireGuard 入口", "wg"),
			huh.NewOption("查看状态", "status"),
			huh.NewOption("重启", "restart"),
			huh.NewOption("停止", "stop"),
			huh.NewOption("启动", "start"),
			huh.NewOption("查看日志", "logs"),
		}
		if rec.Meta.Role == config.RoleServer {
			options = append(options, huh.NewOption("查看加入命令", "token"))
		}
		options = append(options,
			huh.NewOption("删除实例", "delete"),
			huh.NewOption("返回", "back"),
		)

		var act string
		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title(fmt.Sprintf("管理实例: %s（%s）", rec.Meta.Name, roleLabel(rec.Meta.Role))).
					Options(options...).
					Value(&act),
			),
		)
		if err := form.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return nil
			}
			return err
		}

		switch act {
		case "edit":
			if err := RunEditMenu(a, rec.Meta.Name); err != nil && !errors.Is(err, huh.ErrUserAborted) {
				fmt.Println(errStyle.Render("错误: " + err.Error()))
				waitEnter()
			}
			continue
		case "wg":
			if err := RunWireGuardMenu(a, rec.Meta.Name); err != nil && !errors.Is(err, huh.ErrUserAborted) {
				fmt.Println(errStyle.Render("错误: " + err.Error()))
				waitEnter()
			}
			continue
		case "status":
			PrintInstanceStatus(a, rec)
		case "restart":
			if err := a.Runner.Restart(rec.Meta.Name); err != nil {
				fmt.Println(errStyle.Render("错误: " + err.Error()))
			} else {
				fmt.Println(okStyle.Render("已重启"))
			}
		case "stop":
			if err := a.Runner.Stop(rec.Meta.Name); err != nil {
				fmt.Println(errStyle.Render("错误: " + err.Error()))
			} else {
				fmt.Println(okStyle.Render("已停止"))
			}
		case "start":
			if err := a.Runner.Start(rec.Meta.Name); err != nil {
				fmt.Println(errStyle.Render("错误: " + err.Error()))
			} else {
				fmt.Println(okStyle.Render("已启动"))
			}
		case "logs":
			logs, err := a.Runner.Logs(rec.Meta.Name, 40)
			if err != nil && logs == "" {
				fmt.Println(errStyle.Render("错误: " + err.Error()))
			} else {
				fmt.Println(logs)
			}
		case "token":
			tok, err := app.BuildJoinToken(rec)
			if err != nil {
				fmt.Println(errStyle.Render("错误: " + err.Error()))
			} else {
				fmt.Println("加入命令:")
				fmt.Println("  easytier-hub join " + tok)
			}
		case "delete":
			confirm := false
			cForm := huh.NewForm(huh.NewGroup(
				huh.NewConfirm().
					Title(fmt.Sprintf("确认删除实例 %s？", rec.Meta.Name)).
					Affirmative("删除").
					Negative("取消").
					Value(&confirm),
			))
			if err := cForm.Run(); err == nil && confirm {
				if err := a.RemoveInstance(rec.Meta.Name); err != nil {
					fmt.Println(errStyle.Render("错误: " + err.Error()))
				} else {
					fmt.Println(okStyle.Render("已删除"))
					waitEnter()
					return nil
				}
			}
		case "back":
			return nil
		}
		waitEnter()
	}
}
