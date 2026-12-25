package webapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"

	"md-git-notes/internal/app"
	"md-git-notes/internal/errs"
)

var resultType = reflect.TypeOf((*app.Result)(nil))

// maxBodyBytes caps request bodies. Image uploads travel as base64 JSON
// (the backend accepts pictures up to 10MB, so the encoded payload is ~13MB).
const maxBodyBytes = 64 << 20

// RegisterService exposes every exported method of svc that returns *app.Result
// as POST /api/<name>.<Method>, taking a JSON array of arguments and returning
// the same { code, message, data } envelope the Wails bindings use.
func (s *Server) RegisterService(name string, svc any) {
	v := reflect.ValueOf(svc)
	t := v.Type()
	for i := 0; i < t.NumMethod(); i++ {
		// Method(i) is bound to the receiver, so its type lists only the
		// actual arguments (t.Method(i).Type includes the receiver).
		method := v.Method(i)
		mt := method.Type()
		if mt.NumOut() != 1 || mt.Out(0) != resultType {
			continue
		}
		path := "/api/" + name + "." + t.Method(i).Name
		s.mux.Handle("POST "+path, s.auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callMethod(w, r, method, mt)
		})))
	}
}

func callMethod(w http.ResponseWriter, r *http.Request, fn reflect.Value, mt reflect.Type) {
	defer func() {
		if rec := recover(); rec != nil {
			writeResult(w, http.StatusOK, app.Fail(errs.Newf(errs.CodeUnknown, "接口异常：%v", rec)))
		}
	}()

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeResult(w, http.StatusOK, app.Fail(errs.New(errs.CodeUnknown, "请求过大或读取失败")))
		return
	}

	var raw []json.RawMessage
	if trimmed := strings.TrimSpace(string(body)); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
			writeResult(w, http.StatusOK, app.Fail(errs.New(errs.CodeUnknown, "参数格式错误")))
			return
		}
	}

	in := make([]reflect.Value, mt.NumIn())
	for i := 0; i < mt.NumIn(); i++ {
		p := reflect.New(mt.In(i))
		if i < len(raw) && len(raw[i]) > 0 && string(raw[i]) != "null" {
			if err := json.Unmarshal(raw[i], p.Interface()); err != nil {
				writeResult(w, http.StatusOK, app.Fail(errs.New(errs.CodeUnknown, "参数错误："+err.Error())))
				return
			}
		}
		in[i] = p.Elem()
	}

	out := fn.Call(in)
	res, ok := out[0].Interface().(*app.Result)
	if !ok || res == nil {
		writeResult(w, http.StatusOK, app.Fail(errors.New("服务返回为空")))
		return
	}
	writeResult(w, http.StatusOK, res)
}

func writeResult(w http.ResponseWriter, status int, res *app.Result) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(res)
}
