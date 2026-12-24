#pragma once

#include "hw_kernels.h"
#include "hwy/highway.h"

// Convolution kernels for the most common layer sizes, written so that wazero
// needs few memory bounds checks. They add in the same order as the kernels in
// hw_kernels_hw.cpp, so the results are identical.
namespace fdt {
namespace hw {
namespace {

namespace hn = hwy::HWY_NAMESPACE;

// wazero skips the bounds check of an access when an earlier one from the same
// base pointer reached at least as far. Touch reads the last of n floats and
// hides where p comes from, so that accesses to p[0] up to p[n - 1] compile to
// constant offsets from it and need no further checks.
template <typename T>
HWY_INLINE T* Touch(T* p, size_t n) {
    __asm__("" : "+r"(p));
    (void)*reinterpret_cast<const volatile char*>(
        reinterpret_cast<const char*>(p + n) - 1);
    return p;
}

template <size_t kStride, size_t kVectors>
HWY_INLINE void PointwiseBlock(const float* HWY_RESTRICT in,
                               const float* HWY_RESTRICT weights,
                               const float* HWY_RESTRICT biases,
                               float* HWY_RESTRICT out,
                               int channels,
                               bool do_relu) {
    const hn::Full128<float> d;
    using V = hn::Vec<decltype(d)>;
    V acc[kVectors];
    biases = Touch(biases, kVectors * 4);
    for (size_t v = 0; v < kVectors; ++v) {
        acc[v] = hn::LoadU(d, biases + v * 4);
    }
    for (int ic = 0; ic < channels; ic += 4) {
        in = Touch(in, 4);
        weights = Touch(weights, 3 * kStride + kVectors * 4);
        for (size_t i = 0; i < 4; ++i) {
            const V x = hn::Set(d, in[i]);
            for (size_t v = 0; v < kVectors; ++v) {
                acc[v] = hn::MulAdd(
                    x, hn::LoadU(d, weights + i * kStride + v * 4), acc[v]);
            }
        }
        in += 4;
        weights += 4 * kStride;
    }
    out = Touch(out, kVectors * 4);
    for (size_t v = 0; v < kVectors; ++v) {
        hn::StoreU(do_relu ? hn::Max(acc[v], hn::Zero(d)) : acc[v], d, out + v * 4);
    }
}

template <size_t kChannels>
void PointwiseFixed(const ConstBlobView& input,
                    const PackedPointwiseFilter& filter,
                    BlobView& output,
                    bool do_relu) {
    constexpr size_t kBlock = kChannels < 32 ? kChannels : 32;
    const int pixels = output.rows * output.cols;
    const float* in = input.data;
    float* out = output.data;
    for (int i = 0; i < pixels; ++i) {
        for (size_t oc = 0; oc < kChannels; oc += kBlock) {
            PointwiseBlock<kChannels, kBlock / 4>(
                in, filter.weights.data() + oc, filter.biases.data() + oc,
                out + oc, filter.channels, do_relu);
        }
        in += input.channel_step;
        out += kChannels;
    }
}

template <size_t kChannels>
HWY_INLINE void DepthwisePixel(const float* HWY_RESTRICT top,
                               const float* HWY_RESTRICT middle,
                               const float* HWY_RESTRICT bottom,
                               const float* HWY_RESTRICT weights,
                               const float* HWY_RESTRICT biases,
                               float* HWY_RESTRICT out,
                               bool do_relu) {
    const hn::Full128<float> d;
    using V = hn::Vec<decltype(d)>;
    const float* rows[3] = {Touch(top, 3 * kChannels),
                            Touch(middle, 3 * kChannels),
                            Touch(bottom, 3 * kChannels)};
    weights = Touch(weights, 9 * kChannels);
    biases = Touch(biases, kChannels);
    out = Touch(out, kChannels);
#pragma clang loop unroll(full)
    for (size_t ch = 0; ch < kChannels; ch += 16) {
        V acc[4];
        for (size_t v = 0; v < 4; ++v) {
            acc[v] = hn::LoadU(d, biases + ch + v * 4);
        }
#pragma clang loop unroll(full)
        for (size_t i = 0; i < 9; ++i) {
            for (size_t v = 0; v < 4; ++v) {
                acc[v] = hn::MulAdd(
                    hn::LoadU(d, rows[i / 3] + (i % 3) * kChannels + ch + v * 4),
                    hn::LoadU(d, weights + i * kChannels + ch + v * 4), acc[v]);
            }
        }
        for (size_t v = 0; v < 4; ++v) {
            hn::StoreU(do_relu ? hn::Max(acc[v], hn::Zero(d)) : acc[v], d,
                       out + ch + v * 4);
        }
    }
}

}  // namespace
}  // namespace hw
}  // namespace fdt
