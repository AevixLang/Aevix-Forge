#include <stdint.h>
#include <stdio.h>

extern uint64_t aevix_forge_entry(uint64_t, uint64_t, uint64_t);

static uint64_t next(uint64_t *state) {
    *state ^= *state << 13;
    *state ^= *state >> 7;
    *state ^= *state << 17;
    return *state;
}

int main(void) {
    const uint64_t sign = UINT64_C(1) << 63;
    uint64_t state = UINT64_C(0xe4fbd0c53a9172c9);
    unsigned less = 0, other = 0;
    for (unsigned iter = 0; iter < 4096; ++iter) {
        uint64_t a = next(&state), b = next(&state), count = next(&state) % 128;
        if (iter == 0) { a = 0; b = UINT64_MAX; count = 0; }
        if (iter == 1) { a = UINT64_MAX; b = 0; count = 0; }
        uint64_t x = a, y = b;
        for (uint64_t left = count; left != 0; --left) {
            uint64_t sum = x + y;
            x = y;
            y = sum;
        }
        uint64_t expect;
        if ((x ^ sign) < (y ^ sign)) { expect = x * 131 + y; ++less; }
        else { expect = y - x; ++other; }
        if (aevix_forge_entry(a, b, count) != expect) {
            fprintf(stderr, "mismatch at %u\n", iter);
            return 1;
        }
    }
    if (!less || !other) return 2;
    printf("Linux Aevix function: 4096 cases matched; paths %u/%u\n", less, other);
    return 0;
}
