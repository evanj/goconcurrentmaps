#!/bin/bash
# Runs tests and generates all the HTML results

set -euf -o pipefail

go test ./...

go build -o parsebench.exe ./parsebench
for result_file in $(set +f; echo *.txt); do
    echo "# $result_file"
    ./parsebench.exe "$result_file"
done
rm parsebench.exe
