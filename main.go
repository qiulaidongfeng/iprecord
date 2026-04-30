package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

// IPRecord 定义了每条记录的数据结构
type IPRecord struct {
	IP     string `json:"ip"`
	Date   string `json:"date"`
	Remark string `json:"remark"`
}

// DataManager 负责处理数据的加载和保存
type DataManager struct {
	Records []IPRecord
	File    fyne.URI
}

func isMobile() bool {
	return runtime.GOOS == "android" || runtime.GOOS == "ios"
}

func NewDataManager(app fyne.App) *DataManager {
	// 获取应用的存储目录
	storageDir := app.Storage().RootURI()
	// 构建数据文件的 URI
	dataFileURI, err := storage.Child(storageDir, "ip_records.json")
	if err != nil {
		panic(err)
	}
	// 如果在非移动设备，直接使用相对目录即可
	// 避免总是将文件写入C盘
	if !isMobile() {
		dataFileURI = storage.NewFileURI("./ip_records.json")
	}
	return &DataManager{File: dataFileURI}
}

// Load 从 JSON 文件加载数据
func (dm *DataManager) Load() (err error) {
	defer func() {
		if err == io.EOF {
			err = nil
		}
	}()
	// 对于安卓或ios系统，使用Fyne的API进行文件操作
	if isMobile() {
		fd, err := fyne.CurrentApp().Storage().Create(dm.File.Name())
		if err == nil { //如果文件第一次被创建
			fd.Close()
			return err
		}
		if strings.Contains(err.Error(), "exist") { //如果文件之前已经存在
			// 打开文件读取
			file, err := fyne.CurrentApp().Storage().Open(dm.File.Name())
			if err != nil {
				return fmt.Errorf("打开文件失败: %w", err)
			}
			defer file.Close()

			decoder := json.NewDecoder(file)
			return decoder.Decode(&dm.Records)
		}
		return err
	}
	fd, err := os.Open(dm.File.Name())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(fd)
	return decoder.Decode(&dm.Records)
}

// Save 将数据保存到 JSON 文件
func (dm *DataManager) Save() error {
	// 保存前先排序，保证文件内容有序
	sort.Slice(dm.Records, func(i, j int) bool {
		return dm.Records[i].IP < dm.Records[j].IP
	})

	data, err := json.MarshalIndent(dm.Records, "", "  ")
	if err != nil {
		return err
	}
	if !isMobile() {
		return os.WriteFile(dm.File.Path(), data, 0640)
	}
	fd, err := fyne.CurrentApp().Storage().Save(dm.File.Name())
	if err != nil {
		return err
	}
	_, err = fd.Write(data)
	return err
}

// AddRecord 添加一条新记录
func (dm *DataManager) AddRecord(record IPRecord) {
	dm.Records = append(dm.Records, record)
}

func main() {
	myApp := app.New()
	myWindow := myApp.NewWindow("内网 IP 分配记录器")
	myWindow.Resize(fyne.NewSize(500, 600))

	// 初始化数据管理器
	dataManager := NewDataManager(myApp)
	err := dataManager.Load()
	if err != nil {
		dialog.ShowError(fmt.Errorf("加载数据失败: %v", err), myWindow)
	}

	var table *widget.Table
	// 创建表格组件
	table = widget.NewTable(
		// Length 返回行数和列数
		func() (int, int) {
			rows := len(dataManager.Records) + 1
			cols := 4
			return rows, cols
		},
		// CreateCell 创建一个单元格组件
		func() fyne.CanvasObject {
			label := widget.NewLabel("")
			button := widget.NewButton("删除", func() { /* 按钮的处理逻辑将在 UpdateCell 中设置 */ })
			// 默认显示 Label
			button.Hide()
			return container.NewCenter(label, button)
		},
		// UpdateCell 更新单元格内容
		func(id widget.TableCellID, cell fyne.CanvasObject) {
			c := cell.(*fyne.Container)
			label := c.Objects[0].(*widget.Label)
			button := c.Objects[1].(*widget.Button)
			if id.Row == 0 { //如果是第一行，显示列名
				button.Hide()
				label.Show()
				switch id.Col {
				case 0:
					label.SetText("IP")
				case 1:
					label.SetText("添加日期")
				case 2:
					label.SetText("备注")
				case 3:
					button.Hide()
					label.Hide()
				}
				return
			}
			// 显示相应列的数据
			record := dataManager.Records[id.Row-1]
			button.Hide()
			label.Show()
			switch id.Col {
			case 0:
				label.SetText(record.IP)
			case 1:
				t, err := time.Parse(time.RFC3339Nano, record.Date)
				if err != nil {
					dialog.ShowError(err, myWindow)
					return
				}
				label.SetText(t.Format("2006-01-02"))
			case 2:
				label.SetText(record.Remark)
			case 3: //如果删除被点击
				line := id.Row - 1
				button.OnTapped = func() {
					dataManager.Records = slices.Delete(dataManager.Records, line, line+1)
					dataManager.Save()
					table.Refresh()
				}
				label.Hide()
				button.Show()
			}

		},
	)
	table.SetColumnWidth(0, 120) // IP 列宽
	table.SetColumnWidth(1, 100) // Date 列宽
	table.SetColumnWidth(2, 100) // 备注 列宽
	table.SetColumnWidth(3, 100)

	// --- 表单输入组件 ---
	ipEntry := widget.NewEntry()
	ipEntry.PlaceHolder = "例如: 192.168.1.100"
	remarkEntry := widget.NewEntry()
	remarkEntry.PlaceHolder = "备注信息 (可选)"

	// 添加按钮的处理函数
	addButton := widget.NewButton("添加记录", func() {
		ip := strings.TrimSpace(ipEntry.Text)
		remark := strings.TrimSpace(remarkEntry.Text)

		if ip == "" {
			dialog.ShowInformation("提示", "IP 地址和主机名不能为空！", myWindow)
			return
		}

		_, err := netip.ParseAddr(ip)
		if err != nil {
			dialog.ShowInformation("提示", "IP 地址格式不正确", myWindow)
			return
		}

		// 检查 IP 是否已存在
		for _, r := range dataManager.Records {
			if r.IP == ip {
				dialog.ShowError(fmt.Errorf("IP 地址 %s 已存在！", ip), myWindow)
				return
			}
		}

		// 创建新记录
		newRecord := IPRecord{
			IP:     ip,
			Date:   time.Now().Format(time.RFC3339Nano), // 当前日期
			Remark: remark,
		}

		// 添加到数据管理器
		dataManager.AddRecord(newRecord)

		// 保存到文件
		err = dataManager.Save()
		if err != nil {
			dialog.ShowError(fmt.Errorf("保存数据失败: %v", err), myWindow)
			return
		}

		table.Refresh()
		// 清空输入框
		ipEntry.SetText("")
		remarkEntry.SetText("")
		// 发送添加成功通知
		myApp.SendNotification(fyne.NewNotification("IP 记录已添加！", ip+"添加成功"))
	})

	// --- 导出按钮的处理函数 ---
	exportButton := widget.NewButton("导出数据", func() {
		// 使用 Fyne 的存储 API 打开一个保存文件对话框
		dialog.ShowFileSave(func(writer fyne.URIWriteCloser, err error) {
			if err != nil {
				dialog.ShowError(fmt.Errorf("打开保存对话框失败: %v", err), myWindow)
				return
			}
			if writer == nil {
				// 这种情况应该表示用户取消了
				log.Println("导出已取消 (writer is nil)")
				return
			}
			defer writer.Close()

			// 将数据编码为 JSON 并写入到用户选择的文件中
			encoder := json.NewEncoder(writer)
			encoder.SetIndent("", "  ")
			err = encoder.Encode(dataManager.Records)
			if err != nil {
				dialog.ShowError(fmt.Errorf("写入导出文件失败: %v", err), myWindow)
				return
			}
			// 发送导出成功通知
			dialog.ShowInformation("导出成功", fmt.Sprintf("数据已成功导出到: %s", writer.URI().Path()), myWindow)
		}, myWindow)
	})

	loadButton := widget.NewButton("导入数据(覆盖原有数据)", func() {
		dialog.ShowFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(fmt.Errorf("打开导入对话框失败: %v", err), myWindow)
				return
			}
			if reader == nil {
				// 这种情况应该表示用户取消了
				log.Println("导入已取消 (reader is nil)")
				return
			}
			defer reader.Close()

			decode := json.NewDecoder(reader)
			r := []IPRecord{}
			err = decode.Decode(&r)
			if err != nil {
				dialog.ShowError(fmt.Errorf("解析导入文件失败: %v", err), myWindow)
				return
			}
			dataManager.Records = r
			dataManager.Save()
			table.Refresh()
		}, myWindow)
	})

	// --- 布局 ---
	// 表格容器
	tableContainer := container.NewVScroll(table) // 使表格可滚动，在移动设备，这避免显示内容被截断
	tableContainer.SetMinSize(fyne.NewSize(500, 300))

	btn := container.NewGridWithColumns(3, addButton, loadButton, exportButton)
	if isMobile() { //在移动设备，屏幕宽度不足，所以多行显示
		btn = container.NewGridWithRows(2, addButton, container.NewGridWithColumns(2, loadButton, exportButton))
	}

	// 输入表单容器
	formContainer := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("IP 地址 *", ipEntry),
			widget.NewFormItem("备注", remarkEntry),
		),
		btn,
	)

	// 主容器
	content := container.NewBorder(nil, formContainer, nil, nil, tableContainer)
	myWindow.SetContent(content)
	myWindow.ShowAndRun()
}
