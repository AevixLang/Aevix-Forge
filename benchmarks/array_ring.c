#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>

int main(void) {
    int64_t ring[16] = {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15};
    int index = 0;
    int64_t acc = 0;
    for (int i = 0; i < 1600000; ++i) {
        const int64_t next = ring[index] + 3;
        ring[index] = next;
        acc += next;
        if (++index == 16)
            index = 0;
    }
    printf("%" PRId64 "\n", acc);
    return 0;
}
