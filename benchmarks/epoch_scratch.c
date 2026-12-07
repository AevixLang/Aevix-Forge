#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>

int main(void) {
    int64_t acc = 0;
    for (int32_t i = 0; i < 250000; ++i) {
        int32_t scratch[8] = {0};
        const int32_t lane = i % 7;
        scratch[lane] = i + 1;
        acc += (int64_t)scratch[lane] + scratch[lane + 1];
    }
    printf("%" PRId64 "\n", acc);
    return 0;
}
