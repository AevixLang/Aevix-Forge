#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>

int main(void) {
    int64_t state = 1;
    for (int64_t count = 5000000; count > 0; --count) {
        state = (state * 17 + 23) % 1000000007;
    }
    printf("%" PRId64 "\n", state);
    return 0;
}
