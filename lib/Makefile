FDT_REPO = https://github.com/ShiqiYu/libfacedetection
FDT_COMMIT = acf7b254121927e7dced30e233a2e03119f28ea2

HWY_REPO = https://github.com/google/highway
HWY_COMMIT = ac0d5d297b13ab1b89f48484fc7911082d76a93f

BUILD = build
WASM = libfacedetection.wasm

FDT = $(BUILD)/libfacedetection-$(FDT_COMMIT)
HWY = $(BUILD)/highway-$(HWY_COMMIT)

CXX = zig c++
GIT_CLONE = git -c advice.detachedHead=false clone -q --depth 1

FDT_SOURCES = \
	$(FDT)/src/facedetectcnn-data.cpp \
	$(sort $(wildcard $(FDT)/highway/src/*.cpp))

SOURCES = \
	runtime_stubs.cpp \
	wazero_kernels.cpp \
	$(filter-out %/hw_image.cpp %/hw_kernels_hw.cpp,$(FDT_SOURCES))

# -disable-lsr lets wazero skip more memory bounds checks.
CXXFLAGS = \
	--target=wasm32-wasi \
	-std=c++17 \
	-O3 \
	-msimd128 \
	-DHWY_WANT_WASM2 \
	-fno-exceptions \
	-mllvm -disable-lsr \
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

all: $(WASM)

$(FDT):
	$(GIT_CLONE) --revision=$(FDT_COMMIT) $(FDT_REPO) $@

$(HWY):
	$(GIT_CLONE) --revision=$(HWY_COMMIT) $(HWY_REPO) $@

$(WASM): $(FDT) $(HWY)
	$(CXX) $(CXXFLAGS) $(LDFLAGS) -o $@ $(SOURCES)

clean:
	rm -rf $(BUILD)

.PHONY: all clean $(WASM)
