#include <inttypes.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>

extern uint64_t aevix_forge_entry(uint64_t, uint64_t, uint64_t, uint64_t,
                                  uint64_t, uint64_t, uint64_t, uint64_t);

static uint64_t next(uint64_t *state) {
    *state ^= *state << 13;
    *state ^= *state >> 7;
    *state ^= *state << 17;
    return *state;
}

int main(void) {
    uint64_t state = UINT64_C(0xe4fbd0c53a9172c9);
    for (unsigned iter = 0; iter < 4096; ++iter) {
        uint64_t a[8];
        for (size_t j = 0; j < 8; ++j) a[j] = next(&state);
        if (iter == 0) for (size_t j = 0; j < 8; ++j) a[j] = 0;
        if (iter == 1) for (size_t j = 0; j < 8; ++j) a[j] = UINT64_MAX;
        uint64_t expect = (a[0] + a[7]) * (a[6] - a[1]) + a[2] * a[3] -
                          (a[4] + (UINT64_C(1) << 63)) + a[5];
        uint64_t got = aevix_forge_entry(a[0], a[1], a[2], a[3],
                                         a[4], a[5], a[6], a[7]);
        if (got != expect) {
            fprintf(stderr, "case %u: %#" PRIx64 " != %#" PRIx64 "\n", iter, got, expect);
            return 1;
        }
    }
    puts("linux-x86_64 scalar: 4096 cases matched");
    return 0;
}
