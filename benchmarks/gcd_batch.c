#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>

static int32_t gcd(int32_t a, int32_t b) {
    while (b > 0) {
        int32_t r = a % b;
        a = b;
        b = r;
    }
    return a;
}

int main(void) {
    int32_t total = 0;
    for (int32_t i = 1; i <= 200000; i++) {
        int32_t a = (i * 73) % 10007 + 1;
        int32_t b = (i * 31) % 9973 + 1;
        total += gcd(a, b);
    }
    printf("%" PRId32 "\n", total);
    return 0;
}
