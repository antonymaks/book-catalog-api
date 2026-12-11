#!/bin/bash

run_test() {
    NAME="$1"
    METHOD="$2"
    URL="$3"
    DATA="$4"

    echo "===== $NAME ====="

    # Прогрев
    for i in {1..10}; do
        if [ "$METHOD" = "GET" ]; then
            curl -s -o /dev/null "$URL"
        else
            curl -s -o /dev/null \
                -H "Content-Type: application/json" \
                -d "$DATA" \
                "$URL"
        fi
    done

    # 100 измерений
    > /tmp/times.txt

    for i in {1..100}; do
        if [ "$METHOD" = "GET" ]; then
            curl -s -o /dev/null \
                -w "%{time_total}\n" \
                "$URL" >> /tmp/times.txt
        else
            curl -s -o /dev/null \
                -w "%{time_total}\n" \
                -H "Content-Type: application/json" \
                -d "$DATA" \
                "$URL" >> /tmp/times.txt
        fi
    done

    awk '
    BEGIN {
        min = 999999
        max = 0
        sum = 0
    }
    {
        ms = $1 * 1000
        sum += ms

        if (ms < min) min = ms
        if (ms > max) max = ms
    }
    END {
        printf "Requests: 100\n"
        printf "Average: %.3f ms\n", sum / NR
        printf "Min: %.3f ms\n", min
        printf "Max: %.3f ms\n", max
    }' /tmp/times.txt

    echo
}

GRAPHQL_DATA='{"query":"{ book(id: 1) { id title description author { id name } } }"}'

run_test \
    "REST + PostgreSQL" \
    "GET" \
    "http://localhost:8080/books/1"

run_test \
    "REST + MongoDB" \
    "GET" \
    "http://localhost:8081/books/1"

run_test \
    "GraphQL + PostgreSQL" \
    "POST" \
    "http://localhost:8080/graphql" \
    "$GRAPHQL_DATA"

run_test \
    "GraphQL + MongoDB" \
    "POST" \
    "http://localhost:8081/graphql" \
    "$GRAPHQL_DATA"