#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>

__attribute__((noinline))
int64_t write_read(int32_t *buffer, int32_t len, int32_t at, int32_t value) {
    if (at < 0 || at >= len || len <= 1) return -1;
    buffer[at] = value;
    return (int64_t)buffer[at] + (int64_t)buffer[1];
}

__attribute__((noinline))
int64_t forward(int32_t *buffer, int32_t len, int32_t at, int32_t value) {
    return write_read(buffer, len, at, value);
}

int main(void) {
    int64_t sum = 0;
    for (int32_t i = 1; i <= 600000; ++i) {
        int32_t scratch[8] = {0};
        sum += forward(scratch, 8, 0, i);
    }
    printf("%" PRId64 "\n", sum);
    return 0;
}
