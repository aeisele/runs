package example;

import java.nio.file.Path;
import org.junit.jupiter.api.Test;
import static org.junit.jupiter.api.Assertions.*;

class Checks {
    @Test void selected() throws Exception {
        assertEquals("two words", System.getProperty("demo.key"));
        assertEquals("configured", System.getenv("TEST_MODE"));
        assertEquals("work", Path.of("").toAbsolutePath().getFileName().toString());
        assertEquals(21, Runtime.version().feature());
        try (var stream = getClass().getResourceAsStream("/check.txt")) {
            assertEquals("test-resource", new String(stream.readAllBytes()).trim());
        }
        System.out.println("selected ran");
    }

    @Test void second() {
        System.out.println("second ran");
    }
}

class Unrelated {
    @Test void failure() {
        System.out.println("failure ran");
        fail("intentional failure");
    }
}

// Selecting Derived#second must find the inherited test method.
class Derived extends Checks {
}
