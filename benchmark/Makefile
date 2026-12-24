override BUILD = ../lib/build
NATIVE = $(abspath $(BUILD))/libfacedetection.so

# -mod=mod updates go.mod when the parent module needs newer dependencies.
run: $(NATIVE)
	go run -mod=mod . $(ARGS)

test: $(NATIVE)
	go test -mod=mod ./...

# Provides the pinned sources and the list of files to compile.
include ../lib/Makefile

NATIVE_CXX = c++
NATIVE_CXXFLAGS = \
	-std=c++17 \
	-O3 \
	-fPIC \
	-I $(FDT)/src \
	-I $(FDT)/highway/include \
	-I $(FDT)/highway/src \
	-I $(HWY)

# The default backend of the upstream CMake project on x86.
ifeq ($(shell uname -m),x86_64)
NATIVE_CXXFLAGS += \
	-mavx2 \
	-mfma \
	-DFDT_HW_ENABLE_X86_AVX2=1 \
	-DFDT_HW_ENABLE_HYBRID_CEILING=1
endif

$(NATIVE): $(FDT) $(HWY) Makefile
	$(NATIVE_CXX) $(NATIVE_CXXFLAGS) -shared -o $@ $(filter $(FDT)/%,$(SOURCES))

.PHONY: run test
