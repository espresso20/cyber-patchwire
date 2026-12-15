//go:build darwin && cgo

package keychain

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>
#include <string.h>

static CFMutableDictionaryRef pw_query(const char *service, const char *account) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFStringRef s = CFStringCreateWithCString(NULL, service, kCFStringEncodingUTF8);
	CFStringRef a = CFStringCreateWithCString(NULL, account, kCFStringEncodingUTF8);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, s);
	CFDictionarySetValue(q, kSecAttrAccount, a);
	CFRelease(s);
	CFRelease(a);
	return q;
}

// pw_set stores secret, replacing an earlier one. It returns an OSStatus.
static int pw_set(const char *service, const char *account, const char *secret) {
	CFDataRef data = CFDataCreate(NULL, (const UInt8 *)secret, (CFIndex)strlen(secret));
	CFMutableDictionaryRef q = pw_query(service, account);
	CFMutableDictionaryRef add = CFDictionaryCreateMutableCopy(NULL, 0, q);
	CFDictionarySetValue(add, kSecValueData, data);
	OSStatus st = SecItemAdd(add, NULL);
	if (st == errSecDuplicateItem) {
		CFMutableDictionaryRef upd = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
		CFDictionarySetValue(upd, kSecValueData, data);
		st = SecItemUpdate(q, upd);
		CFRelease(upd);
	}
	CFRelease(add);
	CFRelease(q);
	CFRelease(data);
	return (int)st;
}

// pw_get copies the secret into a malloc'd buffer the caller frees.
static int pw_get(const char *service, const char *account, char **out, int *outLen) {
	CFMutableDictionaryRef q = pw_query(service, account);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef res = NULL;
	OSStatus st = SecItemCopyMatching(q, &res);
	CFRelease(q);
	if (st != errSecSuccess) {
		return (int)st;
	}
	CFDataRef data = (CFDataRef)res;
	CFIndex n = CFDataGetLength(data);
	char *buf = malloc((size_t)n + 1);
	memcpy(buf, CFDataGetBytePtr(data), (size_t)n);
	buf[n] = 0;
	*out = buf;
	*outLen = (int)n;
	CFRelease(res);
	return 0;
}

// pw_exists looks for the item by its attributes only. It never returns the secret.
static int pw_exists(const char *service, const char *account) {
	CFMutableDictionaryRef q = pw_query(service, account);
	CFDictionarySetValue(q, kSecReturnAttributes, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef res = NULL;
	OSStatus st = SecItemCopyMatching(q, &res);
	CFRelease(q);
	if (res != NULL) {
		CFRelease(res);
	}
	return (int)st;
}

static int pw_delete(const char *service, const char *account) {
	CFMutableDictionaryRef q = pw_query(service, account);
	OSStatus st = SecItemDelete(q);
	CFRelease(q);
	return (int)st;
}

*/
import "C"

import (
	"fmt"
	"unsafe"
)

// errItemNotFound is errSecItemNotFound.
const errItemNotFound = -25300

// System is the real macOS Keychain. Only the apps use it; tests never do.
type System struct{}

func status(op string, st C.int) error {
	if st == 0 {
		return nil
	}
	return fmt.Errorf("the Keychain refused to %s (code %d)", op, int(st))
}

// Get implements Store.
func (System) Get() (string, error) {
	svc, acc := C.CString(Service), C.CString(Account)
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acc))
	var out *C.char
	var n C.int
	st := C.pw_get(svc, acc, &out, &n) //nolint:gocritic // the duplicate comparison is in cgo's generated pointer check
	if int(st) == errItemNotFound {
		return "", ErrNotFound
	}
	if err := status("read the key", st); err != nil {
		return "", err
	}
	defer func() {
		C.memset(unsafe.Pointer(out), 0, C.size_t(n))
		C.free(unsafe.Pointer(out))
	}()
	return C.GoStringN(out, n), nil
}

// Exists implements Store.
func (System) Exists() (bool, error) {
	svc, acc := C.CString(Service), C.CString(Account)
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acc))
	st := C.pw_exists(svc, acc)
	if int(st) == errItemNotFound {
		return false, nil
	}
	return true, status("look for the key", st)
}

// Set implements Store.
func (System) Set(key string) error {
	svc, acc, sec := C.CString(Service), C.CString(Account), C.CString(key)
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acc))
	defer func() {
		C.memset(unsafe.Pointer(sec), 0, C.size_t(len(key)))
		C.free(unsafe.Pointer(sec))
	}()
	return status("store the key", C.pw_set(svc, acc, sec))
}

// Delete implements Store.
func (System) Delete() error {
	svc, acc := C.CString(Service), C.CString(Account)
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acc))
	st := C.pw_delete(svc, acc)
	if int(st) == errItemNotFound {
		return nil
	}
	return status("remove the key", st)
}

// New returns the real Keychain.
func New() Store { return System{} }

// Where names the place the key is kept, for help texts.
func Where() string { return "the macOS Keychain" }
