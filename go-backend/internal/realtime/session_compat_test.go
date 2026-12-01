package realtime

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestSessionSocketHandshake(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("SELECT .* FROM `user_sessions`").WillReturnRows(sqlmock.NewRows([]string{"tokenHash", "userId", "expiresAt", "createdAt"}).AddRow("stored", 7, time.Now().Add(time.Hour), time.Now()))
	mock.ExpectQuery("SELECT .* FROM `users`").WillReturnRows(sqlmock.NewRows([]string{"id", "username", "role", "active"}).AddRow(7, "admin", "admin", true))
	server := NewSessionServer(db, []string{"http://localhost:3000"})
	defer server.Close(nil)
	mux := http.NewServeMux()
	mux.Handle("/socket.io/", server.ServeHandler(nil))
	httpServer := httptest.NewServer(mux)
	defer httpServer.Close()
	script := `const {createRequire}=require('module');const path=require('path');const {io}=createRequire(path.resolve('../../../web/package.json'))('socket.io-client');const s=io(process.argv[1],{transports:['websocket'],extraHeaders:{Cookie:'insight_session=test-session',Origin:'http://localhost:3000'},reconnection:false,timeout:3000});s.on('connect',()=>{console.log('connected');s.close()});s.on('connect_error',e=>{console.error(e.message);process.exitCode=1;s.close()});`
	cmd := exec.Command("node", "-e", script, httpServer.URL)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("session handshake: %v %s", err, output)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
