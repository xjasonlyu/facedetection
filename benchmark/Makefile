override BUILD = ../lib/build
NATIVE = $(BUILD)/libfacedetection.so

# -mod=mod keeps go.mod in step with the parent module.
run: $(NATIVE)
	go run -mod=mod . $(ARGS)

accuracy: $(NATIVE) data/WIDER_val.zip data/wider_face_split.zip
	go run -mod=mod . -accuracy $(ARGS)

test: $(NATIVE)
	go test -mod=mod ./...

# Defines the sources to compile.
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

# The upstream default on x86.
ifeq ($(shell uname -m),x86_64)
NATIVE_CXXFLAGS += \
	-mavx2 \
	-mfma \
	-DFDT_HW_ENABLE_X86_AVX2=1 \
	-DFDT_HW_ENABLE_HYBRID_CEILING=1
endif

$(NATIVE): $(FDT) $(HWY) Makefile ../lib/Makefile
	$(NATIVE_CXX) $(NATIVE_CXXFLAGS) -shared -o $@ $(FDT_SOURCES)

ifeq ($(shell uname -s),Darwin)
SHA256SUM = shasum -a 256
else
SHA256SUM = sha256sum
endif

WIDER_FACE = https://huggingface.co/datasets/CUHK-CSE/wider_face/resolve/db171f1b7fedf4d3453e81297ff02f9915356d19

data/WIDER_val.zip: SHA256 = f9efbd09f28c5d2d884be8c0eaef3967158c866a593fc36ab0413e4b2a58a17a
data/wider_face_split.zip: SHA256 = c7561e4f5e7a118c249e0a5c5c902b0de90bbf120d7da9fa28d99041f68a8a5c

data/%.zip:
	mkdir -p data
	trap 'rm -f $@.tmp' EXIT; \
	curl -fL -o $@.tmp $(WIDER_FACE)/$@ && \
	echo "$(SHA256)  $@.tmp" | $(SHA256SUM) -c && \
	mv $@.tmp $@

.PHONY: run accuracy test
