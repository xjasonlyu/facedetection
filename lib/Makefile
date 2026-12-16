FDT_REPO = https://github.com/ShiqiYu/libfacedetection
FDT_COMMIT = acf7b254121927e7dced30e233a2e03119f28ea2

HWY_REPO = https://github.com/google/highway
HWY_COMMIT = ac0d5d297b13ab1b89f48484fc7911082d76a93f

WASM2GO = go run github.com/ncruces/wasm2go@v0.4.25

BUILD = build
WASM = libfacedetection.wasm
SCALAR_WASM = $(BUILD)/libfacedetection-scalar.wasm
GO = ../internal/libfacedetection/libfacedetection.go

FDT = $(BUILD)/libfacedetection-$(FDT_COMMIT)
HWY = $(BUILD)/highway-$(HWY_COMMIT)

CXX = zig c++
GIT_CLONE = git -c advice.detachedHead=false clone -q --depth 1

SOURCES = \
	cxa_thread_atexit.cpp \
	$(FDT)/src/facedetectcnn-data.cpp \
	$(sort $(wildcard $(FDT)/highway/src/*.cpp))

CXXFLAGS = \
	--target=wasm32-wasi \
	-std=c++17 \
	-O3 \
	-fno-exceptions \
	-I $(FDT)/src \
	-I $(FDT)/highway/include \
	-I $(FDT)/highway/src \
	-I $(HWY)

LDFLAGS = \
	-mexec-model=reactor \
	-Wl,--no-entry \
	-Wl,--strip-all \
	-Wl,-z,stack-size=65536 \
	-Wl,--export=malloc \
	-Wl,--export=free \
	-Wl,--export=facedetect_hw_cnn

all: $(WASM) $(GO)

$(FDT):
	$(GIT_CLONE) --revision=$(FDT_COMMIT) $(FDT_REPO) $@

$(HWY):
	$(GIT_CLONE) --revision=$(HWY_COMMIT) $(HWY_REPO) $@

$(WASM): CXXFLAGS += -msimd128

$(WASM) $(SCALAR_WASM): $(FDT) $(HWY)
	$(CXX) $(CXXFLAGS) $(LDFLAGS) -o $@ $(SOURCES)

# wasm2go does not support SIMD.
$(GO): $(SCALAR_WASM)
	mkdir -p $(@D)
	$(WASM2GO) -pkg libfacedetection -unsafe -o $@ $<

clean:
	rm -rf $(BUILD)

.PHONY: all clean $(WASM) $(SCALAR_WASM)
