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

static uint64_t mix(uint64_t a, uint64_t b, uint64_t c, uint64_t d,
                    uint64_t e, uint64_t f, uint64_t g, uint64_t h) {
    return (a + h) * (g - b) + c * d - e + f;
}

int main(void) {
    uint64_t state = UINT64_C(0xe4fbd0c53a9172c9);
    for (unsigned iter = 0; iter < 4096; ++iter) {
        uint64_t a[8];
        for (unsigned j = 0; j < 8; ++j) a[j] = next(&state);
        uint64_t want = mix(a[7], a[6], a[5], a[4], a[3], a[2], a[1], a[0]) * a[3]
                      + mix(a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7]);
        if (aevix_forge_entry(a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7]) != want) return 1;
    }
    puts("linux-x86_64 private calls: 4096 cases matched");
    return 0;
}
