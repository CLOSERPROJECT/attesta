package identitytest_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

// Every method of the Store is answered by the func field of its name, with the
// arguments as given; without one it answers and does not panic.
func TestStoreHandsEveryCallToItsFunc(t *testing.T) {
	contract := reflect.TypeOf((*identity.Store)(nil)).Elem()
	for i := range contract.NumMethod() {
		method := contract.Method(i)
		t.Run(method.Name, func(t *testing.T) {
			args := make([]reflect.Value, method.Type.NumIn())
			for n := range args {
				args[n] = sample(method.Type.In(n), n)
			}

			reflect.ValueOf(&identitytest.Store{}).MethodByName(method.Name).Call(args)

			fake := &identitytest.Store{RespectEmailVerified: true}
			field := reflect.ValueOf(fake).Elem().FieldByName(method.Name + "Func")
			if !field.IsValid() {
				t.Fatalf("no field %sFunc", method.Name)
			}
			var got []reflect.Value
			field.Set(reflect.MakeFunc(field.Type(), func(in []reflect.Value) []reflect.Value {
				got = in
				out := make([]reflect.Value, field.Type().NumOut())
				for n := range out {
					out[n] = reflect.Zero(field.Type().Out(n))
				}
				return out
			}))
			reflect.ValueOf(fake).MethodByName(method.Name).Call(args)
			if len(got) != len(args) {
				t.Fatalf("func got %d arguments, want %d", len(got), len(args))
			}
			for n := range args {
				if !reflect.DeepEqual(got[n].Interface(), args[n].Interface()) {
					t.Fatalf("argument %d = %v, want %v", n, got[n], args[n])
				}
			}
		})
	}
}

// Distinct by position, so that two arguments of one type cannot be swapped.
func sample(typ reflect.Type, n int) reflect.Value {
	value := reflect.New(typ).Elem()
	switch {
	case typ == reflect.TypeOf((*context.Context)(nil)).Elem():
		value.Set(reflect.ValueOf(context.Background()))
	case typ.Kind() == reflect.String:
		value.SetString(string(rune('a' + n)))
	case typ.Kind() == reflect.Bool:
		value.SetBool(true)
	case typ.Kind() == reflect.Slice:
		value.Set(reflect.MakeSlice(typ, n, n))
	}
	return value
}

// Handler tests rely on a signed-in fake user being allowed into the app.
func TestStoreVerifiesTheCurrentUserUnlessTold(t *testing.T) {
	current := func(context.Context, string) (identity.User, error) { return identity.User{ID: "u"}, nil }
	for _, respect := range []bool{false, true} {
		fake := &identitytest.Store{RespectEmailVerified: respect, GetCurrentUserFunc: current}
		user, err := fake.GetCurrentUser(context.Background(), "secret")
		if err != nil || user.EmailVerified == respect {
			t.Fatalf("respect=%v: user=%#v err=%v", respect, user, err)
		}
	}
}
