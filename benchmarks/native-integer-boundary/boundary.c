#include <stdint.h>

static int32_t saved;

void boundary_set(int32_t value) { saved = value; }
int32_t boundary_negative(void) { return saved - 1; }
uint32_t boundary_unsigned(void) { return UINT32_MAX; }
uint64_t boundary_wide(void) { return UINT64_MAX; }
int64_t boundary_fold(int32_t a, uint32_t b, int64_t c, int32_t d,
                      uint32_t e, int64_t f) {
    return (int64_t)a + (int64_t)b * 2 + c * 3 + (int64_t)d * 5 +
           (int64_t)e * 7 + f * 11;
}
