package realtime

import (
	"context"
	"crypto/subtle"
	"errors"
	"strconv"
	"strings"
	"time"

	sio "github.com/zishang520/socket.io/servers/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
)

// NewServer keeps the existing Socket.IO protocol, token handshake, and dataset rooms.
func NewServer(db *gorm.DB, accessToken string, origins []string) *sio.Server {
	return newServer(db, accessToken, origins, false)
}

func NewSessionServer(db *gorm.DB, origins []string) *sio.Server {
	return newServer(db, "", origins, true)
}

func newServer(db *gorm.DB, accessToken string, origins []string, sessions bool) *sio.Server {
	options := sio.DefaultServerOptions()
	options.SetCors(&types.Cors{Origin: origins, Methods: []string{"GET", "POST"}, Credentials: sessions})
	server := sio.NewServer(nil, options)
	server.Use(func(client *sio.Socket, next func(*sio.ExtendedError)) {
		if sessions {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			user, _, err := auth.Authenticate(ctx, db, client.Request().Request())
			if err != nil {
				next(sio.NewExtendedError("unauthorized", nil))
				return
			}
			client.SetData(user)
		}
		if accessToken != "" {
			candidate, _ := client.Handshake().Auth["token"].(string)
			if subtle.ConstantTimeCompare([]byte(candidate), []byte(accessToken)) != 1 {
				next(sio.NewExtendedError("unauthorized", nil))
				return
			}
		}
		next(nil)
	})
	_ = server.On("connection", func(args ...any) {
		client := args[0].(*sio.Socket)
		var user data.User
		if sessions {
			var ok bool
			user, ok = client.Data().(data.User)
			if !ok {
				client.Disconnect(true)
				return
			}
			client.Join(sio.Room("user:" + strconv.FormatUint(user.ID, 10)))
		}
		_ = client.On("join-dataset", func(values ...any) {
			if len(values) == 0 {
				return
			}
			datasetID, ok := values[0].(string)
			if !ok {
				return
			}
			id, err := strconv.ParseUint(datasetID, 10, 64)
			if err != nil || strings.TrimSpace(datasetID) == "" {
				_ = client.Emit("join-error", map[string]string{"datasetId": datasetID, "error": "无效的数据集 id"})
				return
			}
			var dataset data.Dataset
			if err := db.Select("id").First(&dataset, id).Error; err != nil {
				message := "无效的数据集 id"
				if errors.Is(err, gorm.ErrRecordNotFound) {
					message = "数据集不存在"
				}
				_ = client.Emit("join-error", map[string]string{"datasetId": datasetID, "error": message})
				return
			}
			if sessions && user.Role != "admin" {
				var count int64
				if db.Model(&data.DatasetPermission{}).Where("userId = ? AND datasetId = ? AND permission = ?", user.ID, datasetID, "view").Count(&count).Error != nil || count == 0 {
					_ = client.Emit("join-error", map[string]string{"datasetId": datasetID, "error": "没有此评论集的查看权限"})
					return
				}
			}
			client.Join(sio.Room("dataset:" + datasetID))
		})
		_ = client.On("leave-dataset", func(values ...any) {
			if len(values) == 0 {
				return
			}
			datasetID, ok := values[0].(string)
			if ok {
				client.Leave(sio.Room("dataset:" + datasetID))
			}
		})
	})
	return server
}
