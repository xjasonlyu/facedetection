// libc++abi omits __cxa_thread_atexit in single-threaded wasm builds, but the
// thread_local workspaces need it. A reactor instance never exits its thread.
extern "C" int __cxa_thread_atexit(void (*)(void *), void *, void *) { return 0; }
