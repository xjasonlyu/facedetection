FDT_REPO = https://github.com/ShiqiYu/libfacedetection
FDT_COMMIT = acf7b254121927e7dced30e233a2e03119f28ea2

HWY_REPO = https://github.com/google/highway
HWY_COMMIT = ac0d5d297b13ab1b89f48484fc7911082d76a93f

BUILD = build
FDT_SRC = $(BUILD)/libfacedetection-$(FDT_COMMIT)
HWY_SRC = $(BUILD)/highway-$(HWY_COMMIT)

CXX = zig c++

SOURCES = \
	cxa_thread_atexit.cpp \
	$(FDT_SRC)/src/facedetectcnn-data.cpp \
	$(FDT_SRC)/highway/src/*.cpp

CXXFLAGS = \
	--target=wasm32-wasi \
	-std=c++17 \
	-O3 \
	-msimd128 \
	-fno-exceptions \
	-I $(FDT_SRC)/src \
	-I $(FDT_SRC)/highway/include \
	-I $(FDT_SRC)/highway/src \
	-I $(HWY_SRC)

LDFLAGS = \
	-mexec-model=reactor \
	-Wl,--no-entry \
	-Wl,--strip-all \
	-Wl,-z,stack-size=65536 \
	-Wl,--export=malloc \
	-Wl,--export=free \
	-Wl,--export=facedetect_hw_cnn

all: facedetection.wasm.gz

$(FDT_SRC):
	$(call fetch,$@,$(FDT_REPO),$(FDT_COMMIT))

$(HWY_SRC):
	$(call fetch,$@,$(HWY_REPO),$(HWY_COMMIT))

$(BUILD)/facedetection.wasm: $(FDT_SRC) $(HWY_SRC)
	$(CXX) $(CXXFLAGS) $(LDFLAGS) -o $@ $(SOURCES)

facedetection.wasm.gz: $(BUILD)/facedetection.wasm
	gzip -9 -n -c $< > $@

clean:
	rm -rf $(BUILD)

.PHONY: all clean $(BUILD)/facedetection.wasm

define fetch
	git -c advice.detachedHead=false clone -q --depth 1 --revision=$(3) $(2) $(1)
endef
