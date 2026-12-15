ZIG ?= zig
ZIG_VERSION = 0.17.1

FDT_REPO = https://github.com/ShiqiYu/libfacedetection
FDT_COMMIT = acf7b254121927e7dced30e233a2e03119f28ea2  # master

HWY_REPO = https://github.com/google/highway
HWY_COMMIT = ac0d5d297b13ab1b89f48484fc7911082d76a93f  # 1.3.0

BUILD = build
FDT = $(BUILD)/libfacedetection-$(FDT_COMMIT)
HWY = $(BUILD)/highway-$(HWY_COMMIT)

SOURCES = \
	cxa_thread_atexit.cpp \
	$(FDT)/src/facedetectcnn-data.cpp \
	$(addprefix $(FDT)/highway/src/, \
		facedetect_hw.cpp \
		hw_blob.cpp \
		hw_filter.cpp \
		hw_image.cpp \
		hw_kernels_hw.cpp \
		hw_kernels_intrinsics.cpp \
		hw_kernels_scalar.cpp \
		hw_layers.cpp \
		hw_model.cpp \
		hw_network.cpp \
		hw_postprocess.cpp)

CXXFLAGS = \
	-target wasm32-wasi \
	-std=c++17 \
	-O3 \
	-msimd128 \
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

all: facedetection.wasm

facedetection.wasm: $(SOURCES) | zig-version $(HWY)
	$(ZIG) c++ $(CXXFLAGS) $(LDFLAGS) -o $@ $(SOURCES)

$(FDT)/%: | $(FDT)
	@test -f $@

$(FDT):
	$(call fetch,$@,$(FDT_REPO),$(FDT_COMMIT))

$(HWY):
	$(call fetch,$@,$(HWY_REPO),$(HWY_COMMIT))

zig-version:
	@test "$$($(ZIG) version)" = "$(ZIG_VERSION)" || \
		{ echo "zig $(ZIG_VERSION) is required, found $$($(ZIG) version)"; exit 1; }

clean:
	rm -rf $(BUILD)

.PHONY: all zig-version clean

# fetch shallow-clones a single commit: $(call fetch,dir,repo,commit)
define fetch
	rm -rf $(1).tmp
	git init -q $(1).tmp
	git -C $(1).tmp fetch -q --depth 1 $(2) $(3)
	git -C $(1).tmp checkout -q FETCH_HEAD
	mv $(1).tmp $(1)
endef
