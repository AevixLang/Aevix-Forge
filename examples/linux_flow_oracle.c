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
    unsigned signed_yes = 0, unsigned_yes = 0, neither = 0;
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
        if ((x ^ sign) < (y ^ sign)) { expect = x * 131 + y; ++signed_yes; }
        else if (x < y) { expect = x - y; ++unsigned_yes; }
        else { expect = y - x; ++neither; }
        if (aevix_forge_entry(a, b, count) != expect) {
            fprintf(stderr, "mismatch at %u\n", iter);
            return 1;
        }
    }
    if (!signed_yes || !unsigned_yes || !neither) return 2;
    printf("linux-x86_64 CFG: 4096 cases matched; paths %u/%u/%u\n",
           signed_yes, unsigned_yes, neither);
    return 0;
}
