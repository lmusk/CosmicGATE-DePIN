# __main__.py
import sys

# If we detect that this is the resource_tracker invocation, bail out early
if len(sys.argv) >= 4 and "resource_tracker" in sys.argv[-1]:
    # This is the child process started by multiprocessing to track resources
    sys.exit(0)

from cosmicgateai.app import main

if __name__ == "__main__":
    print(">>> Starting CosmicGateAI main entry")
    app = main()
    app.main_loop()
    print(">>> Exiting CosmicGateAI main entry")