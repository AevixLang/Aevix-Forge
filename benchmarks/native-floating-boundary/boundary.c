#include <stdint.h>

double boundary_fp_mix(double a, int32_t b, float c, uint32_t d,
                       int64_t e, double f) {
    return 2.0*a + 11.0*b + 3.0*c + 13.0*d + 17.0*e + 19.0*f;
}

float boundary_fp_short(float a, int32_t b, double c) {
    return (float)(a*c + b);
}

float boundary_fp_zero(float a) { return a; }

int32_t boundary_fp_code(double a, int32_t b, float c) {
    return (a == 2.5 && c == -1.25f) ? b : 0;
}
