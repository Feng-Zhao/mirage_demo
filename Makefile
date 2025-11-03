build:
	rm -f main
	go build -o main main.go util.go

run:build
	if [ ! -f test_1280x704_25fps.h264]; then
		echo "test_1280x704_25fps.h264 not found"
		exit 1
	fi
	./main