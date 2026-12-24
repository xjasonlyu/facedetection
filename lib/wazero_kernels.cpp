// Replaces the image conversion and the convolution kernels of libfacedetection
// for the most common sizes with versions that need few memory bounds checks in
// wazero. They add in the same order as upstream, so the results are identical.
// Small changes to this file can make it slower, so run the benchmark after any.

#include "hw_kernels.h"

// Rename the upstream functions, which still handle the other sizes.
#define ImageToInitialBlobHwTo UpstreamImageToInitialBlobHwTo
#include "hw_image.cpp"
#undef ImageToInitialBlobHwTo

#define Pointwise1x1PlannedHw UpstreamPointwise1x1PlannedHw
#define Pointwise1x1PlannedHwRelu UpstreamPointwise1x1PlannedHwRelu
#define Depthwise3x3Hw UpstreamDepthwise3x3Hw
#define Depthwise3x3HwRelu UpstreamDepthwise3x3HwRelu
#include "hw_kernels_hw.cpp"
#undef Pointwise1x1PlannedHw
#undef Pointwise1x1PlannedHwRelu
#undef Depthwise3x3Hw
#undef Depthwise3x3HwRelu

namespace fdt {
namespace hw {
namespace {

// wazero skips the bounds check of an access when an earlier one from the same
// base pointer reached at least as far. Touch reads the last byte of p[n - 1]
// and hides where p comes from, so that accesses to p[0] up to p[n - 1] compile
// to constant offsets from it and need no further checks.
template <typename T>
HWY_INLINE T* Touch(T* p, size_t n) {
    __asm__("" : "+r"(p));
    (void)*reinterpret_cast<const volatile char*>(
        reinterpret_cast<const char*>(p + n) - 1);
    return p;
}

// Converts the 3x3 pixels around (x, y), which must all be inside the image.
HWY_INLINE void ConvertPatch(const unsigned char* image,
                             size_t step,
                             int x,
                             int y,
                             float* out) {
    const hn::Full128<float> d;
    const hn::Rebind<int32_t, decltype(d)> di;
    const hn::Rebind<uint8_t, decltype(d)> du;
    out = Touch(out, 32);
    const unsigned char* in = image + step * (y - 1) + 3 * (x - 1);
#pragma clang loop unroll(full)
    for (size_t i = 0; i < 27; i += 9) {
        in = Touch(in, 9);
        for (size_t j = 0; j < 8; j += 4) {
            const auto x4 = hn::PromoteTo(di, hn::LoadU(du, in + j));
            hn::StoreU(hn::ConvertTo(d, x4), d, out + i + j);
        }
        out[i + 8] = static_cast<float>(in[8]);
        in += step;
    }
    hn::StoreU(hn::Zero(d), d, out + 27);
    out[31] = 0.0f;
}

template <size_t kStride, size_t kVectors, size_t kPixels>
HWY_INLINE void PointwiseBlock(const float* HWY_RESTRICT in,
                               size_t in_step,
                               const float* HWY_RESTRICT weights,
                               const float* HWY_RESTRICT biases,
                               float* HWY_RESTRICT out,
                               int channels,
                               bool do_relu) {
    const hn::Full128<float> d;
    using V = hn::Vec<decltype(d)>;
    V acc[kPixels][kVectors];
    const float* pixels[kPixels];
    biases = Touch(biases, kVectors * 4);
    for (size_t p = 0; p < kPixels; ++p) {
        pixels[p] = in + p * in_step;
        for (size_t v = 0; v < kVectors; ++v) {
            acc[p][v] = hn::LoadU(d, biases + v * 4);
        }
    }
    for (int ic = 0; ic < channels; ic += 4) {
        for (size_t p = 0; p < kPixels; ++p) {
            pixels[p] = Touch(pixels[p], 4);
        }
        weights = Touch(weights, 3 * kStride + kVectors * 4);
        for (size_t i = 0; i < 4; ++i) {
            V x[kPixels];
            for (size_t p = 0; p < kPixels; ++p) {
                x[p] = hn::Set(d, pixels[p][i]);
            }
            for (size_t v = 0; v < kVectors; ++v) {
                const V w = hn::LoadU(d, weights + i * kStride + v * 4);
                for (size_t p = 0; p < kPixels; ++p) {
                    acc[p][v] = hn::MulAdd(x[p], w, acc[p][v]);
                }
            }
        }
        for (size_t p = 0; p < kPixels; ++p) {
            pixels[p] += 4;
        }
        weights += 4 * kStride;
    }
    out = Touch(out, (kPixels - 1) * kStride + kVectors * 4);
    for (size_t p = 0; p < kPixels; ++p) {
        for (size_t v = 0; v < kVectors; ++v) {
            hn::StoreU(do_relu ? hn::Max(acc[p][v], hn::Zero(d)) : acc[p][v], d,
                       out + p * kStride + v * 4);
        }
    }
}

// Returns the number of input channels without the last ones whose weights are
// all zero, in steps of 4. The first layer has 32 but uses only 27 of them.
int UsedChannels(const PackedPointwiseFilter& filter) {
    const size_t step = 4 * static_cast<size_t>(filter.padded_out_channels);
    int channels = filter.channels;
    for (; channels > 0; channels -= 4) {
        const float* end = filter.weights.data() + channels / 4 * step;
        if (std::any_of(end - step, end, [](float w) { return w != 0.0f; })) {
            break;
        }
    }
    return channels;
}

template <size_t kChannels>
void PointwiseFixed(const ConstBlobView& input,
                    const PackedPointwiseFilter& filter,
                    BlobView& output,
                    bool do_relu) {
    constexpr size_t kBlock = kChannels < 32 ? kChannels : 32;
    // Two pixels of 16 channels fit in the registers.
    constexpr int kPixels = kChannels == 16 ? 2 : 1;
    const int channels = UsedChannels(filter);
    const int pixels = output.rows * output.cols;
    const float* in = input.data;
    float* out = output.data;
    int i = 0;
    for (; i + kPixels <= pixels; i += kPixels) {
        for (size_t oc = 0; oc < kChannels; oc += kBlock) {
            PointwiseBlock<kChannels, kBlock / 4, kPixels>(
                in, input.channel_step, filter.weights.data() + oc,
                filter.biases.data() + oc, out + oc, channels, do_relu);
        }
        in += kPixels * input.channel_step;
        out += kPixels * kChannels;
    }
    if (i < pixels) {
        PointwiseBlock<kChannels, kBlock / 4, 1>(
            in, input.channel_step, filter.weights.data(), filter.biases.data(),
            out, channels, do_relu);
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

template <size_t kChannels>
void DepthwiseFixed(const ConstBlobView& input,
                    const ConstBlobView& weights,
                    const float* biases,
                    BlobView& output,
                    bool do_relu) {
    const float* weight_ptrs[9];
    for (int i = 0; i < 9; ++i) {
        weight_ptrs[i] = Ptr(weights, 0, i);
    }
    for (int row = 0; row < output.rows; ++row) {
        for (int col = 0; col < output.cols; ++col) {
            if (row > 0 && row + 1 < input.rows && col > 0 &&
                col + 1 < input.cols) {
                DepthwisePixel<kChannels>(
                    Ptr(input, row - 1, col - 1), Ptr(input, row, col - 1),
                    Ptr(input, row + 1, col - 1), weights.data, biases,
                    Ptr(output, row, col), do_relu);
            } else {
                Depthwise3x3BoundaryLoop(hn::ScalableTag<float>(), input,
                                         weight_ptrs, biases, output, row, col,
                                         do_relu);
            }
        }
    }
}

// The heads have 64 input channels and few output channels. The sums depend on
// the vector size, so it must be the same as in DotProductHw.
void HeadPointwise(const ConstBlobView& input,
                   const ConstBlobView& weights,
                   const float* biases,
                   BlobView& output) {
    const hn::ScalableTag<float> d;
    using V = hn::Vec<decltype(d)>;
    const int pixels = output.rows * output.cols;
    const size_t step = output.channel_step;
    const float* pixel = input.data;
    float* out = output.data;
    int i = 0;
    for (; i + 4 <= pixels; i += 4) {
        for (int ch = 0; ch < output.channels; ++ch) {
            const float* in = Touch(pixel, 4 * 64);
            const float* w = Touch(Ptr(weights, 0, ch), 64);
            V acc[4] = {hn::Zero(d), hn::Zero(d), hn::Zero(d), hn::Zero(d)};
#pragma clang loop unroll(full)
            for (size_t ic = 0; ic < 64; ic += hn::MaxLanes(d)) {
                const V x = hn::LoadU(d, w + ic);
                for (size_t p = 0; p < 4; ++p) {
                    acc[p] =
                        hn::MulAdd(hn::LoadU(d, in + p * 64 + ic), x, acc[p]);
                }
            }
            for (size_t p = 0; p < 4; ++p) {
                out[p * step + ch] = hn::ReduceSum(d, acc[p]) + biases[ch];
            }
        }
        pixel += 4 * 64;
        out += 4 * step;
    }
    for (; i < pixels; ++i) {
        for (int ch = 0; ch < output.channels; ++ch) {
            out[ch] = DotProductHw(pixel, Ptr(weights, 0, ch), 64) + biases[ch];
        }
        pixel += 64;
        out += step;
    }
}

// Pointwise and Depthwise return false if there is no kernel for the layer size.
bool Pointwise(const ConstBlobView& input,
               const PointwisePlan& plan,
               BlobView& output,
               bool do_relu) {
    const PackedPointwiseFilter& filter = plan.packed;
    if (plan.strategy != PointwiseStrategy::kPacked ||
        filter.channels % 4 != 0 ||
        filter.out_channels != output.channel_step) {
        return false;
    }
    switch (filter.out_channels) {
        case 16:
            PointwiseFixed<16>(input, filter, output, do_relu);
            return true;
        case 32:
            PointwiseFixed<32>(input, filter, output, do_relu);
            return true;
        case 64:
            PointwiseFixed<64>(input, filter, output, do_relu);
            return true;
    }
    return false;
}

bool Depthwise(const ConstBlobView& input,
               const ConstBlobView& weights,
               const float* biases,
               BlobView& output,
               bool do_relu) {
    if (output.channels != input.channel_step ||
        output.channels != weights.channel_step) {
        return false;
    }
    switch (output.channels) {
        case 16:
            DepthwiseFixed<16>(input, weights, biases, output, do_relu);
            return true;
        case 32:
            DepthwiseFixed<32>(input, weights, biases, output, do_relu);
            return true;
        case 64:
            DepthwiseFixed<64>(input, weights, biases, output, do_relu);
            return true;
    }
    return false;
}

}  // namespace

void ImageToInitialBlobHwTo(const unsigned char* image,
                            int width,
                            int height,
                            int channels,
                            int step,
                            HwBlob* output,
                            int pad_divisor) {
    if (channels != 3) {
        UpstreamImageToInitialBlobHwTo(image, width, height, channels, step,
                                       output, pad_divisor);
        return;
    }
    const int rows = ((height - 1) / pad_divisor + 1) * pad_divisor / 2;
    const int cols = ((width - 1) / pad_divisor + 1) * pad_divisor / 2;
    output->ResizeForOverwrite(rows, cols, 32);
    for (int row = 0; row < rows; ++row) {
        for (int col = 0; col < cols; ++col) {
            const int y = row * 2;
            const int x = col * 2;
            float* out = output->Ptr(row, col);
            if (y > 0 && y + 1 < height && x > 0 && x + 1 < width) {
                ConvertPatch(image, step, x, y, out);
                continue;
            }
            for (int i = 0; i < 32; ++i) {
                out[i] = 0.0f;
            }
            for (int i = 0; i < 9; ++i) {
                const int in_y = y + i / 3 - 1;
                const int in_x = x + i % 3 - 1;
                if (in_y < 0 || in_y >= height || in_x < 0 || in_x >= width) {
                    continue;
                }
                for (int ch = 0; ch < 3; ++ch) {
                    out[i * 3 + ch] =
                        image[static_cast<size_t>(step) * in_y + in_x * 3 + ch];
                }
            }
        }
    }
}

void Pointwise1x1PlannedHw(const ConstBlobView& input,
                           const ConstBlobView& weights,
                           const float* biases,
                           const PointwisePlan& plan,
                           BlobView& output) {
    if (plan.strategy == PointwiseStrategy::kPrimitive &&
        input.channels == 64 && input.channel_step == 64) {
        HeadPointwise(input, weights, biases, output);
    } else if (!Pointwise(input, plan, output, false)) {
        UpstreamPointwise1x1PlannedHw(input, weights, biases, plan, output);
    }
}

void Pointwise1x1PlannedHwRelu(const ConstBlobView& input,
                               const ConstBlobView& weights,
                               const float* biases,
                               const PointwisePlan& plan,
                               BlobView& output) {
    if (!Pointwise(input, plan, output, true)) {
        UpstreamPointwise1x1PlannedHwRelu(input, weights, biases, plan, output);
    }
}

void Depthwise3x3Hw(const ConstBlobView& input,
                    const ConstBlobView& weights,
                    const float* biases,
                    BlobView& output) {
    if (!Depthwise(input, weights, biases, output, false)) {
        UpstreamDepthwise3x3Hw(input, weights, biases, output);
    }
}

void Depthwise3x3HwRelu(const ConstBlobView& input,
                        const ConstBlobView& weights,
                        const float* biases,
                        BlobView& output) {
    if (!Depthwise(input, weights, biases, output, true)) {
        UpstreamDepthwise3x3HwRelu(input, weights, biases, output);
    }
}

}  // namespace hw
}  // namespace fdt
