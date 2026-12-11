#!/bin/bash

REQUESTS_PER_USER=20
USERS_LIST=(1 5 10 25 50 100)

run_load_test() {
    NAME="$1"
    METHOD="$2"
    URL="$3"
    DATA="$4"

    echo
    echo "===== $NAME ====="
    echo "Requests per user: $REQUESTS_PER_USER"
    echo

    for USERS in "${USERS_LIST[@]}"; do

        TOTAL_REQUESTS=$((USERS * REQUESTS_PER_USER))

        START=$(date +%s%N)

        for ((u=1; u<=USERS; u++)); do
            (
                for ((r=1; r<=REQUESTS_PER_USER; r++)); do

                    if [ "$METHOD" = "GET" ]; then
                        curl -s -o /dev/null "$URL"
                    else
                        curl -s -o /dev/null \
                            -H "Content-Type: application/json" \
                            -d "$DATA" \
                            "$URL"
                    fi

                done
            ) &
        done

        wait

        END=$(date +%s%N)

        ELAPSED_NS=$((END - START))

        RPS=$(awk -v requests="$TOTAL_REQUESTS" \
                  -v ns="$ELAPSED_NS" \
                  'BEGIN {
                      seconds = ns / 1000000000
                      printf "%.2f", requests / seconds
                  }')

        TIME=$(awk -v ns="$ELAPSED_NS" \
                   'BEGIN {
                       printf "%.3f", ns / 1000000000
                   }')

        printf "Users: %-3d | Requests: %-4d | Time: %7s s | RPS: %8s\n" \
            "$USERS" "$TOTAL_REQUESTS" "$TIME" "$RPS"

    done
}

GRAPHQL_DATA='{"query":"{ book(id: 1) { id title description author { id name } } }"}'

run_load_test \
    "REST + PostgreSQL" \
    "GET" \
    "http://localhost:8080/books/1"

run_load_test \
    "REST + MongoDB" \
    "GET" \
    "http://localhost:8081/books/1"

run_load_test \
    "GraphQL + PostgreSQL" \
    "POST" \
    "http://localhost:8080/graphql" \
    "$GRAPHQL_DATA"

run_load_test \
    "GraphQL + MongoDB" \
    "POST" \
    "http://localhost:8081/graphql" \
    "$GRAPHQL_DATA"