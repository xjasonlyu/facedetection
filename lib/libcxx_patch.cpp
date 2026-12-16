#include <__verbose_abort>

// The default version prints to stderr, which needs WASI.
_LIBCPP_BEGIN_NAMESPACE_STD
[[noreturn]] void __libcpp_verbose_abort(const char *, ...) noexcept { __builtin_trap(); }
_LIBCPP_END_NAMESPACE_STD

// An instance never exits, so there is no need to register destructors.
// libc++abi also omits __cxa_thread_atexit in single-threaded Wasm builds.
extern "C" int __cxa_atexit(void (*)(void *), void *, void *) { return 0; }
extern "C" int __cxa_thread_atexit(void (*)(void *), void *, void *) { return 0; }
