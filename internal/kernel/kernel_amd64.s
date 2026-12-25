#include "textflag.h"

// DI: out, SI: in, DX: weights, BX: biases, R8: blocks, R9: inStep,
// R10: channels, Y15: floor
#define LOAD_ARGS \
	MOVQ out+0(FP), DI            \
	MOVQ in+8(FP), SI             \
	MOVQ weights+16(FP), DX       \
	MOVQ biases+24(FP), BX        \
	MOVQ blocks+32(FP), R8        \
	MOVQ inStep+40(FP), R9        \
	MOVQ channels+48(FP), R10     \
	VBROADCASTSS floor+56(FP), Y15

#define STORE_SUMS \
	VMAXPS  Y15, Y0, Y0   \
	VMAXPS  Y15, Y1, Y1   \
	VMAXPS  Y15, Y2, Y2   \
	VMAXPS  Y15, Y3, Y3   \
	VMAXPS  Y15, Y4, Y4   \
	VMAXPS  Y15, Y5, Y5   \
	VMAXPS  Y15, Y6, Y6   \
	VMAXPS  Y15, Y7, Y7   \
	VMOVUPS Y0, (DI)      \
	VMOVUPS Y1, 32(DI)    \
	VMOVUPS Y2, 64(DI)    \
	VMOVUPS Y3, 96(DI)    \
	VMOVUPS Y4, 128(DI)   \
	VMOVUPS Y5, 160(DI)   \
	VMOVUPS Y6, 192(DI)   \
	VMOVUPS Y7, 224(DI)   \
	ADDQ    $256, DI

// func pointwise4x16(out, in, weights, biases *byte, blocks, inStep, channels int, floor float32)
TEXT ·pointwise4x16(SB), NOSPLIT, $0-60
	LOAD_ARGS

block:
	VMOVUPS (BX), Y0
	VMOVUPS 32(BX), Y1
	VMOVAPS Y0, Y2
	VMOVAPS Y1, Y3
	VMOVAPS Y0, Y4
	VMOVAPS Y1, Y5
	VMOVAPS Y0, Y6
	VMOVAPS Y1, Y7
	MOVQ    SI, R11
	LEAQ    (R11)(R9*1), R12
	LEAQ    (R12)(R9*1), R13
	LEAQ    (R13)(R9*1), AX
	LEAQ    (AX)(R9*1), SI
	MOVQ    DX, R14
	MOVQ    R10, CX

channel:
	VMOVUPS      (R14), Y8
	VMOVUPS      32(R14), Y9
	VBROADCASTSS (R11), Y10
	VBROADCASTSS (R12), Y11
	VBROADCASTSS (R13), Y12
	VBROADCASTSS (AX), Y13
	VFMADD231PS  Y8, Y10, Y0
	VFMADD231PS  Y9, Y10, Y1
	VFMADD231PS  Y8, Y11, Y2
	VFMADD231PS  Y9, Y11, Y3
	VFMADD231PS  Y8, Y12, Y4
	VFMADD231PS  Y9, Y12, Y5
	VFMADD231PS  Y8, Y13, Y6
	VFMADD231PS  Y9, Y13, Y7
	ADDQ         $4, R11
	ADDQ         $4, R12
	ADDQ         $4, R13
	ADDQ         $4, AX
	ADDQ         $64, R14
	DECQ         CX
	JNZ          channel

	STORE_SUMS
	DECQ R8
	JNZ  block
	VZEROUPPER
	RET

// func pointwise2x32(out, in, weights, biases *byte, blocks, inStep, channels int, floor float32)
TEXT ·pointwise2x32(SB), NOSPLIT, $0-60
	LOAD_ARGS

block:
	VMOVUPS (BX), Y0
	VMOVUPS 32(BX), Y1
	VMOVUPS 64(BX), Y2
	VMOVUPS 96(BX), Y3
	VMOVAPS Y0, Y4
	VMOVAPS Y1, Y5
	VMOVAPS Y2, Y6
	VMOVAPS Y3, Y7
	MOVQ    SI, R11
	LEAQ    (R11)(R9*1), R12
	LEAQ    (R12)(R9*1), SI
	MOVQ    DX, R14
	MOVQ    R10, CX

channel:
	VMOVUPS      (R14), Y8
	VMOVUPS      32(R14), Y9
	VMOVUPS      64(R14), Y10
	VMOVUPS      96(R14), Y11
	VBROADCASTSS (R11), Y12
	VBROADCASTSS (R12), Y13
	VFMADD231PS  Y8, Y12, Y0
	VFMADD231PS  Y9, Y12, Y1
	VFMADD231PS  Y10, Y12, Y2
	VFMADD231PS  Y11, Y12, Y3
	VFMADD231PS  Y8, Y13, Y4
	VFMADD231PS  Y9, Y13, Y5
	VFMADD231PS  Y10, Y13, Y6
	VFMADD231PS  Y11, Y13, Y7
	ADDQ         $4, R11
	ADDQ         $4, R12
	ADDQ         $128, R14
	DECQ         CX
	JNZ          channel

	STORE_SUMS
	DECQ R8
	JNZ  block
	VZEROUPPER
	RET

// func pointwise1x64(out, in, weights, biases *byte, blocks, inStep, channels int, floor float32)
TEXT ·pointwise1x64(SB), NOSPLIT, $0-60
	LOAD_ARGS

block:
	VMOVUPS (BX), Y0
	VMOVUPS 32(BX), Y1
	VMOVUPS 64(BX), Y2
	VMOVUPS 96(BX), Y3
	VMOVUPS 128(BX), Y4
	VMOVUPS 160(BX), Y5
	VMOVUPS 192(BX), Y6
	VMOVUPS 224(BX), Y7
	MOVQ    SI, R11
	ADDQ    R9, SI
	MOVQ    DX, R14
	MOVQ    R10, CX

channel:
	VBROADCASTSS (R11), Y8
	VFMADD231PS  (R14), Y8, Y0
	VFMADD231PS  32(R14), Y8, Y1
	VFMADD231PS  64(R14), Y8, Y2
	VFMADD231PS  96(R14), Y8, Y3
	VFMADD231PS  128(R14), Y8, Y4
	VFMADD231PS  160(R14), Y8, Y5
	VFMADD231PS  192(R14), Y8, Y6
	VFMADD231PS  224(R14), Y8, Y7
	ADDQ         $4, R11
	ADDQ         $256, R14
	DECQ         CX
	JNZ          channel

	STORE_SUMS
	DECQ R8
	JNZ  block
	VZEROUPPER
	RET
