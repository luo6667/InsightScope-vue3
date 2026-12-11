package realtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	sio "github.com/zishang520/socket.io/servers/socket/v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestReplayUpdatesReachOnlyTheOwnersAuthenticatedSockets(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{7, 7, 8} {
		mock.ExpectQuery("SELECT .* FROM `user_sessions`").WillReturnRows(sqlmock.NewRows([]string{"tokenHash", "userId", "expiresAt", "createdAt"}).AddRow("test", id, time.Now().Add(time.Hour), time.Now()))
		mock.ExpectQuery("SELECT .* FROM `users`").WillReturnRows(sqlmock.NewRows([]string{"id", "username", "role", "active"}).AddRow(id, "viewer", "admin", true))
	}
	server := NewSessionServer(db, []string{"http://localhost:3000"})
	defer server.Close(nil)
	bus := Bus{Socket: server}
	raw, err := json.Marshal(Event{DatasetID: "12", UserID: "7", Name: "replay:update", Payload: json.RawMessage(`{"inflow":1,"revision":2}`)})
	if err != nil {
		t.Fatal(err)
	}
	_ = server.On("connection", func(args ...any) {
		socket := args[0].(*sio.Socket)
		// All clients share the dataset, but only the owner may receive this replay.
		socket.Join(sio.Room("dataset:12"))
		_ = socket.On("request-live", func(_ ...any) { bus.forward(string(raw)) })
	})
	mux := http.NewServeMux()
	mux.Handle("/socket.io/", server.ServeHandler(nil))
	httpServer := httptest.NewServer(mux)
	defer httpServer.Close()
	script := `const {createRequire}=require('module');const path=require('path');const {io}=createRequire(path.resolve('../../../web/package.json'))('socket.io-client');
 const clients=[],counts=[0,0,0];let failed=false;
 const fail=message=>{failed=true;console.error(message);process.exitCode=1;for(const socket of clients)socket.close()};
 const timer=setTimeout(()=>fail('private replay timeout'),5000);
 (async()=>{
 for(let i=0;i<3;i++){
  await new Promise((resolve,reject)=>{const socket=io(process.argv[1],{forceNew:true,transports:['websocket'],extraHeaders:{Cookie:'insight_session=test-'+i,Origin:'http://localhost:3000'},reconnection:false,timeout:3000});clients.push(socket);
  socket.on('replay:update',event=>{if(event.userId!=='7'||event.datasetId!=='12'||event.snapshot.inflow!==1)fail('invalid private replay payload');counts[i]++});socket.on('connect',resolve);socket.on('connect_error',reject)});
 }
 clients[0].emit('request-live');
 setTimeout(()=>{clearTimeout(timer);if(counts.join(',')!=='1,1,0')fail('cross-account replay delivery: '+counts);for(const socket of clients)socket.close();if(!failed)console.log('private replay isolated across authenticated accounts')},300);
 })().catch(error=>{clearTimeout(timer);fail(error.message)});`
	if output, err := exec.Command("node", "-e", script, httpServer.URL).CombinedOutput(); err != nil {
		t.Fatalf("private replay: %v %s", err, output)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
